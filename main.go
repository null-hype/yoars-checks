// A Dagger toolchain over the YOARS corpus (Zenodo record 23755352, v1.0.1).
//
// The one piece of logic here is the replay: a run's shared repo, rebuilt as
// it stood at a cut from the agents' own write/edit calls. Everything that
// judges a workspace is YOARS's own harness code, run unchanged.
//
// Every argument has a default (the first case of the timed-advice
// experiment), so `dagger check` needs nothing typed; a project that installs
// this as a toolchain changes the case through customizations.
package main

import (
	"context"
	"dagger/yoars-workspace/internal/dagger"
	"fmt"
)

// Pinned by the record's SHA256SUMS; dag.HTTP refuses anything else.
const (
	corpusURL    = "https://zenodo.org/api/records/23755352/files/corpus.tar.zst/content"
	corpusSHA    = "sha256:d9677542daf1170df6cfbf98bf44afacc3558c0b5730d1b73e790363b8939e3f"
	companionURL = "https://zenodo.org/api/records/23755352/files/what-does-a-message-protocol-add-src.tar.gz/content"
	companionSHA = "sha256:48719201c8c677740557f232398ae7de68e34f634b92a4c98d378f128e7cfeff"
)

type YoarsWorkspace struct{}

// Run: one corpus run and the companion harness, fetched by checksum.
func (m *YoarsWorkspace) Run(
	// +optional
	// +default="deepseek-flash-232735"
	name string,
	// An unpacked corpus/runs/<name>; fetched from Zenodo when omitted.
	// +optional
	runDir *dagger.Directory,
	// The unpacked companion repository (what-does-a-message-protocol-add/);
	// fetched from Zenodo when omitted.
	// +optional
	companion *dagger.Directory,
) *Run {
	if runDir != nil && companion != nil {
		return &Run{Name: name, Dir: runDir, Companion: companion, Harness: companion.Directory("harness")}
	}
	unpacked := dag.Container().From("alpine:3.20").
		WithExec([]string{"apk", "add", "--no-cache", "zstd", "tar"}).
		WithFile("/dl/corpus.tar.zst", dag.HTTP(corpusURL, dagger.HTTPOpts{Checksum: corpusSHA})).
		WithFile("/dl/companion.tar.gz", dag.HTTP(companionURL, dagger.HTTPOpts{Checksum: companionSHA})).
		WithWorkdir("/data").
		WithExec([]string{"tar", "--zstd", "-xf", "/dl/corpus.tar.zst", "corpus/runs/" + name}).
		WithExec([]string{"tar", "-xzf", "/dl/companion.tar.gz"})
	return &Run{
		Name:    name,
		Dir:     unpacked.Directory("/data/corpus/runs/" + name),
		Companion: unpacked.Directory("/data/what-does-a-message-protocol-add"),
		Harness:   unpacked.Directory("/data/what-does-a-message-protocol-add/harness"),
	}
}

// Workspace: shorthand for run(name).workspace(cut), with the case's defaults.
func (m *YoarsWorkspace) Workspace(
	ctx context.Context,
	// +optional
	// +default="deepseek-flash-232735"
	run string,
	// +optional
	// +default="2026-08-25T23:29:40"
	cut string,
	// +optional
	runDir *dagger.Directory,
	// +optional
	companion *dagger.Directory,
) (*dagger.Directory, error) {
	return m.Run(run, runDir, companion).Workspace(ctx, cut)
}

// OriginalVerdict: YOARS's own score_v4.py, run unchanged on the original
// export, gives the SHAPE the companion recorded for this run. This is the
// expected result any replay of the run is later held to.
// +check
func (m *YoarsWorkspace) OriginalVerdict(
	ctx context.Context,
	// +optional
	// +default="deepseek-flash-232735"
	run string,
	// +optional
	runDir *dagger.Directory,
	// +optional
	companion *dagger.Directory,
) (string, error) {
	r := m.Run(run, runDir, companion)
	got, err := r.Shape(ctx, r.Dir)
	if err != nil {
		return "", err
	}
	want, err := r.RecordedShape(ctx)
	if err != nil {
		return "", err
	}
	if got != want {
		return "", fmt.Errorf("score_v4 on the original export says %q; the companion recorded %q", got, want)
	}
	return got, nil
}
