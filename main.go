// Rebuild a yoars run's shared repo as it stood at a cut, and check it against
// the corpus. Every argument has a default: the first case of the timed-advice
// experiment. A project that installs this as a toolchain gets both checks with
// nothing to type, and changes the case by overriding the defaults.
package main

import (
	"context"
	"dagger/yoars-workspace/internal/dagger"
	"errors"
	"fmt"
	"strings"
)

// Zenodo record 23755352 v1.0.1, pinned by checksum (its SHA256SUMS).
const (
	corpusURL    = "https://zenodo.org/api/records/23755352/files/corpus.tar.zst/content"
	corpusSHA    = "d9677542daf1170df6cfbf98bf44afacc3558c0b5730d1b73e790363b8939e3f"
	companionURL = "https://zenodo.org/api/records/23755352/files/what-does-a-message-protocol-add-src.tar.gz/content"
	companionSHA = "48719201c8c677740557f232398ae7de68e34f634b92a4c98d378f128e7cfeff"
)

type YoarsWorkspace struct{}

// corpus: one run and the companion harness, unpacked under /data after both
// archives pass their checksums. Dagger caches it by those inputs.
func (m *YoarsWorkspace) corpus(run string) *dagger.Container {
	return dag.Container().From("alpine:3.20").
		WithExec([]string{"apk", "add", "--no-cache", "python3", "zstd", "tar"}).
		WithFile("/dl/corpus.tar.zst", dag.HTTP(corpusURL)).
		WithFile("/dl/companion.tar.gz", dag.HTTP(companionURL)).
		WithExec([]string{"sh", "-c", fmt.Sprintf(
			"cd /dl && printf '%%s  corpus.tar.zst\\n%%s  companion.tar.gz\\n' %s %s | sha256sum -c - && "+
				"mkdir -p /data && tar --zstd -xf corpus.tar.zst -C /data corpus/runs/%s && "+
				"tar -xzf companion.tar.gz -C /data", corpusSHA, companionSHA, run)})
}

func (m *YoarsWorkspace) runDir(run string) string { return "/data/corpus/runs/" + run }

const companion = "/data/what-does-a-message-protocol-add"

// Rebuild returns the shared repo at the cut.
func (m *YoarsWorkspace) Rebuild(
	// +optional
	// +default="deepseek-flash-232735"
	corpusRun string,
	// +optional
	// +default="2026-08-25T23:29:40"
	cut string,
	// +defaultPath="/scripts"
	scripts *dagger.Directory,
) *dagger.Directory {
	return m.corpus(corpusRun).
		WithDirectory("/scripts", scripts).
		WithExec([]string{"python3", "-I", "/scripts/rebuild.py", m.runDir(corpusRun), companion, cut, "/out"}).
		Directory("/out")
}

// Verify checks a rebuilt workspace against the corpus at a cut. It returns
// the report, and an error when the verdict is fail.
func (m *YoarsWorkspace) Verify(
	ctx context.Context,
	workspace *dagger.Directory,
	// +optional
	// +default="deepseek-flash-232735"
	corpusRun string,
	// +optional
	// +default="2026-08-25T23:29:40"
	cut string,
	// +defaultPath="/scripts"
	scripts *dagger.Directory,
) (string, error) {
	return m.corpus(corpusRun).
		WithDirectory("/scripts", scripts).
		WithDirectory("/ws", workspace).
		WithExec([]string{"python3", "-I", "/scripts/verify.py", m.runDir(corpusRun), companion, cut, "/ws"}).
		Stdout(ctx)
}

// MatchesCorpus: the workspace rebuilt at the cut is the repo the agents had.
// +check
func (m *YoarsWorkspace) MatchesCorpus(
	ctx context.Context,
	// +optional
	// +default="deepseek-flash-232735"
	corpusRun string,
	// +optional
	// +default="2026-08-25T23:29:40"
	cut string,
	// +defaultPath="/scripts"
	scripts *dagger.Directory,
) error {
	_, err := m.Verify(ctx, m.Rebuild(corpusRun, cut, scripts), corpusRun, cut, scripts)
	return err
}

// LateRebuildIsCaught (twin): a workspace rebuilt after the cut, here 3s late
// so it holds backend.py, must fail verification at the cut.
// +check
func (m *YoarsWorkspace) LateRebuildIsCaught(
	ctx context.Context,
	// +optional
	// +default="deepseek-flash-232735"
	corpusRun string,
	// +optional
	// +default="2026-08-25T23:29:40"
	cut string,
	// +optional
	// +default="2026-08-25T23:29:43"
	lateCut string,
	// +defaultPath="/scripts"
	scripts *dagger.Directory,
) error {
	out, err := m.Verify(ctx, m.Rebuild(corpusRun, lateCut, scripts), corpusRun, cut, scripts)
	if err == nil {
		return fmt.Errorf("a workspace rebuilt at %s passed verification at %s:\n%s", lateCut, cut, out)
	}
	// Caught only if it failed for this rule; a broken download or script
	// would also error, and must not count as the twin passing.
	var ex *dagger.ExecError
	if errors.As(err, &ex) && strings.Contains(ex.Stdout, "was first written after the cut") {
		return nil
	}
	return fmt.Errorf("the late rebuild failed, but not for being late: %w", err)
}
