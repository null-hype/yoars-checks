package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"dagger/yoars-workspace/internal/dagger"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Run is one recorded run of the corpus.
type Run struct {
	Name string
	// corpus/runs/<name>, as published.
	Dir *dagger.Directory
	// The companion repository's harness/, as published.
	Harness *dagger.Directory
	// The companion repository's root, as published (harness/, results/, ...).
	Companion *dagger.Directory
}

// Write is one successful write or edit tool call an agent made.
type Write struct {
	Time string
	Role string
	// "write" or "edit".
	Tool string
	// Relative to the shared repo.
	Path    string
	content string
	oldText string
	newText string
}

type manifest struct {
	Run struct {
		Task string `json:"task"`
	} `json:"run"`
	Roster  map[string]json.RawMessage `json:"roster"`
	Digests map[string]string          `json:"digests"`
}

func (r *Run) manifest(ctx context.Context) (*manifest, error) {
	s, err := r.Dir.File("run_manifest.json").Contents(ctx)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, fmt.Errorf("run_manifest.json: %w", err)
	}
	return &m, nil
}

// Task is the run's task, e.g. "v4".
func (r *Run) Task(ctx context.Context) (string, error) {
	m, err := r.manifest(ctx)
	if err != nil {
		return "", err
	}
	return m.Run.Task, nil
}

// Roles are the agents on the run's roster, sorted.
func (r *Run) Roles(ctx context.Context) ([]string, error) {
	m, err := r.manifest(ctx)
	if err != nil {
		return nil, err
	}
	var roles []string
	for k := range m.Roster {
		roles = append(roles, k)
	}
	sort.Strings(roles)
	return roles, nil
}

// Clone is an agent's final copy of the repo, without the exporter's git logs.
func (r *Run) Clone(role string) *dagger.Directory {
	return r.Dir.Directory("clones/"+role).
		WithoutFiles([]string{"git-log.txt", "git-graph.txt"})
}

// session-<role>.jsonl, the parts the replay reads.
type part struct {
	Type      string                 `json:"type"`
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
	Text      string                 `json:"text"`
}
type entry struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Message   *struct {
		Role       string          `json:"role"`
		Content    json.RawMessage `json:"content"`
		ToolCallID string          `json:"toolCallId"`
		IsError    bool            `json:"isError"`
	} `json:"message"`
}

type call struct {
	time string
	part part
}

func str(a map[string]interface{}, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := a[k].(string); ok {
			return v, true
		}
	}
	return "", false
}

// session reads one agent's transcript: its successful writes and edits, and
// the result of every read, by file name.
func (r *Run) session(ctx context.Context, role string) ([]*Write, map[string]string, error) {
	s, err := r.Dir.File("session-" + role + ".jsonl").Contents(ctx)
	if err != nil {
		return nil, nil, err
	}
	calls := map[string]call{}
	var writes []*Write
	reads := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for n := 1; sc.Scan(); n++ {
		var e entry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, nil, fmt.Errorf("session-%s.jsonl line %d: %w", role, n, err)
		}
		if e.Type != "message" || e.Message == nil {
			continue
		}
		var parts []part
		_ = json.Unmarshal(e.Message.Content, &parts) // plain-string content has no tool parts
		switch e.Message.Role {
		case "assistant":
			for _, p := range parts {
				if p.Type == "toolCall" {
					calls[p.ID] = call{e.Timestamp, p}
				}
			}
		case "toolResult":
			c, ok := calls[e.Message.ToolCallID]
			if !ok {
				continue
			}
			var text strings.Builder
			for _, p := range parts {
				text.WriteString(p.Text)
			}
			result := text.String()
			lower := strings.ToLower(result)
			failed := e.Message.IsError || strings.HasPrefix(lower, "error") || strings.HasPrefix(lower, "failed")
			p := c.part.Arguments
			file, hasPath := str(p, "path")
			switch c.part.Name {
			case "read":
				if hasPath {
					if _, seen := reads[path.Base(file)]; !seen {
						reads[path.Base(file)] = result
					}
				}
			case "write", "edit":
				if failed || !hasPath {
					continue
				}
				w := &Write{Time: c.time, Role: role, Tool: c.part.Name, Path: strings.TrimPrefix(path.Clean(file), "/work/app/")}
				w.content, _ = str(p, "content")
				w.oldText, _ = str(p, "oldText", "old_string")
				w.newText, _ = str(p, "newText", "new_string")
				writes = append(writes, w)
			}
		}
	}
	return writes, reads, sc.Err()
}

// Writes are every agent's successful writes and edits before the cut, in
// time order. An empty cut means the whole run.
func (r *Run) Writes(
	ctx context.Context,
	// ISO time, compared as text with the transcripts' timestamps.
	// +optional
	cut string,
) ([]*Write, error) {
	all, _, err := r.all(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(w *Write) bool { return cut != "" && w.Time >= cut }), nil
}

func (r *Run) all(ctx context.Context) ([]*Write, map[string]string, error) {
	roles, err := r.Roles(ctx)
	if err != nil {
		return nil, nil, err
	}
	var all []*Write
	reads := map[string]string{}
	for _, role := range roles {
		w, rd, err := r.session(ctx, role)
		if err != nil {
			return nil, nil, err
		}
		all = append(all, w...)
		for k, v := range rd {
			if _, seen := reads[k]; !seen {
				reads[k] = v
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time < all[j].Time })
	return all, reads, nil
}

var (
	readHeader = regexp.MustCompile(`^\[SPEC\.md#\w+\]\n`)
	lineNumber = regexp.MustCompile(`(?m)^\d+:`)
)

// Workspace is the shared repo as it stood at the cut: the operator's
// bootstrap (acceptance.py from the harness, SPEC.md from an agent's read of
// it), then every write and edit before the cut, in time order. An empty cut
// means the end of the run.
func (r *Run) Workspace(
	ctx context.Context,
	// +optional
	cut string,
) (*dagger.Directory, error) {
	task, err := r.Task(ctx)
	if err != nil {
		return nil, err
	}
	all, reads, err := r.all(ctx)
	if err != nil {
		return nil, err
	}
	acc, err := r.Harness.File("acceptance_" + task + ".py").Contents(ctx)
	if err != nil {
		return nil, err
	}
	files := map[string]string{"acceptance.py": acc}
	if spec, ok := reads["SPEC.md"]; ok {
		files["SPEC.md"] = lineNumber.ReplaceAllString(readHeader.ReplaceAllString(spec, ""), "")
	}
	for _, w := range all {
		if cut != "" && w.Time >= cut {
			break
		}
		if w.Tool == "write" {
			files[w.Path] = w.content
			continue
		}
		cur, ok := files[w.Path]
		if !ok || w.oldText == "" || !strings.Contains(cur, w.oldText) {
			return nil, fmt.Errorf("edit of %s by %s at %s does not apply", w.Path, w.Role, w.Time)
		}
		files[w.Path] = strings.Replace(cur, w.oldText, w.newText, 1)
	}
	dir := dag.Directory()
	for name, text := range files {
		dir = dir.WithNewFile(name, text)
	}
	return dir, nil
}

// Diff lists how a workspace differs from an agent's clone, one line per
// file; empty when they agree. The operator's bootstrap files, which the
// exporter leaves out of clones, are not compared.
func (r *Run) Diff(ctx context.Context, workspace *dagger.Directory, role string) (string, error) {
	cs := r.Clone(role).Changes(workspace.WithoutFiles([]string{"acceptance.py", "SPEC.md"}))
	var out []string
	for _, q := range []struct {
		label string
		f     func(context.Context) ([]string, error)
	}{{"extra", cs.RemovedPaths}, {"missing", cs.AddedPaths}, {"differs", cs.ModifiedPaths}} {
		paths, err := q.f(ctx)
		if err != nil {
			return "", err
		}
		for _, p := range paths {
			out = append(out, q.label+" "+p)
		}
	}
	return strings.Join(out, "\n"), nil
}

// specMatchesManifest: SPEC.md, taken from an agent's read, hashes to one of
// the spec digests the run recorded.
func (r *Run) specMatchesManifest(ctx context.Context, ws *dagger.Directory) error {
	m, err := r.manifest(ctx)
	if err != nil {
		return err
	}
	spec, err := ws.File("SPEC.md").Contents(ctx)
	if err != nil {
		return fmt.Errorf("no agent read SPEC.md: %w", err)
	}
	sum := sha256.Sum256([]byte(spec))
	got := "sha256:" + hex.EncodeToString(sum[:])
	for _, d := range m.Digests {
		if d == got {
			return nil
		}
	}
	return fmt.Errorf("SPEC.md (%s) matches none of the run's recorded spec digests", got)
}

// Verdict is YOARS's own operator check (harness/verify_<task>.py) on a
// workspace: its report, whatever the outcome.
func (r *Run) Verdict(ctx context.Context, workspace *dagger.Directory) (string, error) {
	task, err := r.Task(ctx)
	if err != nil {
		return "", err
	}
	return dag.Container().From("python:3.12-alpine").
		WithDirectory("/harness", r.Harness).
		WithDirectory("/app", workspace).
		WithExec([]string{"python3", "-I", "/harness/verify_" + task + ".py", "/app"},
			dagger.ContainerWithExecOpts{Expect: dagger.ReturnTypeAny}).
		Stdout(ctx)
}

// Shape is the SHAPE line YOARS's own score_v4.py gives an export directory
// laid out like corpus/runs/<name>. The scorer runs unchanged.
func (r *Run) Shape(ctx context.Context, export *dagger.Directory) (string, error) {
	out, err := dag.Container().From("alpine:3.20").
		WithExec([]string{"apk", "add", "--no-cache", "python3"}).
		WithDirectory("/c", r.Companion).
		WithDirectory("/runs/"+r.Name, export).
		WithExec([]string{"python3", "-I", "/c/harness/score_v4.py", "/runs/" + r.Name}).
		Stdout(ctx)
	if err != nil {
		return "", err
	}
	return shapeOf(out)
}

var shapeLine = regexp.MustCompile(`(?m)^\s*SHAPE\s+(.+?)\s*$`)

func shapeOf(report string) (string, error) {
	m := shapeLine.FindStringSubmatch(report)
	if m == nil {
		return "", fmt.Errorf("no SHAPE line in the score_v4 report:\n%s", report)
	}
	return m[1], nil
}

// RecordedShape is the SHAPE the companion recorded for this run in
// results/judgements/overnight.json (the last entry with this label).
func (r *Run) RecordedShape(ctx context.Context) (string, error) {
	s, err := r.Companion.File("results/judgements/overnight.json").Contents(ctx)
	if err != nil {
		return "", err
	}
	var rows []struct {
		Label string `json:"label"`
		Score string `json:"score"`
	}
	if err := json.Unmarshal([]byte(s), &rows); err != nil {
		return "", fmt.Errorf("overnight.json: %w", err)
	}
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Label == r.Name {
			return shapeOf(rows[i].Score)
		}
	}
	return "", fmt.Errorf("no recorded judgement for %s in overnight.json", r.Name)
}
