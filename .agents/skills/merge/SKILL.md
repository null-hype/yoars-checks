---
name: merge
description: >-
  Merge (land) the current change in the yoars-checks repository
  (github.com/null-hype/yoars-checks) into main by fast-forwarding origin/main
  after local and GitHub Actions checks pass on the exact commit. Invoke only
  when the user has explicitly asked to merge or land the change, not for
  review, preparation, running checks, or skill installation.
disable-model-invocation: true
metadata:
  delta-action: land
---

# Merge a change into yoars-checks `main`

This skill applies only to the yoars-checks repository (remote `origin` =
`https://github.com/null-hype/yoars-checks.git`). If the current repository is
not that one, stop and say this skill does not apply.

Invoking this skill (including via `/merge`) is the explicit merge request.
Do not reply that you are waiting for a merge request, and do not ask again
whether to merge. Carry the workflow through to a merged, verified `main`, or
stop on a genuine blocker and report that the change has **not** merged and
why.

## Facts this workflow relies on

- Target branch: `main` (GitHub default branch). The repo has no pull
  requests in its history, history is linear, and `main` has no branch
  protection. Changes land as a fast-forward push to `origin/main`.
  Never force-push `main`; never create merge or squash commits.
- CI: `.github/workflows/checks.yml`, workflow `checks`, triggers on `push`
  to any branch; one job per entry in `matrix.check` (currently
  `loop-works`), each running `dagger --progress=plain check <name>` with
  Dagger 0.21.8.
- Dagger engine version is pinned in `dagger.json` (`engineVersion: v0.21.8`).
- Commit style (see `git log`): a short descriptive subject, sometimes with an
  `area:` prefix (e.g. `ladder: ...`, `yoars-workspace: ...`), an explanatory
  body when useful, and a `Co-Authored-By:` trailer for agent-authored work.
- Conflict preference: resolve conflicts automatically when the intended
  result is clear, preserving unrelated work. Pause (report not merged and
  wait for the user) when intent is ambiguous, a resolution would be unsafe,
  or checks fail.

## 1. Preflight

```sh
git remote get-url origin          # must be github.com/null-hype/yoars-checks
git fetch origin
git status --short
git branch --show-current
```

- If `dagger version` does not report v0.21.8, or `gh auth status` shows no
  logged-in account, stop: blocker.
- If HEAD is detached or on `main`, stop and ask which branch holds the change
  unless the request makes it clear.
- Uncommitted changes: if they belong to the change being merged, stage them
  explicitly by path (including deletions, e.g. `git add -A -- <paths>`) and
  commit non-interactively (`git commit -m ... -m ...`) in the repo's style.
  If any changes look unrelated or their scope is unclear, stop and ask; never
  discard or stash-and-forget them.
- If the branch has no commits beyond `origin/main`
  (`git rev-list --count origin/main..HEAD` is 0), there is nothing to merge:
  report that.

## 2. Rebase onto the current `origin/main`

```sh
git rebase origin/main
```

On conflicts: resolve when the intended result is clear, `git add` the
resolved files, and `GIT_EDITOR=true git rebase --continue`. If the intent is
ambiguous or unsafe, `git rebase --abort` and stop: report the conflicting
files and that nothing merged. Never use interactive rebase.

## 3. Local verification

Run from the repository root (source: README.md `dagger check`; CI command in
`.github/workflows/checks.yml`):

```sh
dagger check                         # all checks
dagger --progress=plain check <name> # a single check, as CI runs it
```

Run `dagger check` for the whole module; if that is impractical (e.g. the
corpus download is unavailable), at minimum run each check the change adds or
touches plus every check in the CI matrix, and say which you ran. Any failure
stops the merge. A local pass does not replace the CI gate below.

## 4. Required CI on the exact commit

```sh
SHA=$(git rev-parse HEAD)
git push origin HEAD:refs/heads/<branch>    # use --force-with-lease only if the
                                            # branch was rebased and only for
                                            # the feature branch, never main
gh run list -R null-hype/yoars-checks --workflow checks --commit "$SHA" \
  --json databaseId,status,conclusion,headSha
gh run watch <databaseId> -R null-hype/yoars-checks --exit-status
gh run view <databaseId> -R null-hype/yoars-checks --json conclusion,jobs
```

- Poll `gh run list` until a run for `$SHA` appears (a short wait loop is
  fine); if none appears after a few minutes, that is a blocker.
- Every job in the run (one per `matrix.check` entry) must have conclusion
  `success`. Pending, failed, cancelled, skipped, or missing results are not
  success: stop and report. Do not re-run a genuinely failed job to get past
  it; a re-run is acceptable only for a clearly infrastructural failure, and
  you must say so.
- If the change adds a `// +check` function that is not in `matrix.check`,
  note that CI does not cover it, and rely on its local run.

## 5. Merge (fast-forward `main`)

```sh
git fetch origin
git merge-base --is-ancestor origin/main "$SHA"   # must succeed
git push origin "$SHA":refs/heads/main            # no --force
```

If `origin/main` moved (ancestor check fails or the push is rejected), go
back to step 2 and repeat local verification and CI for the new commit
before pushing again.

## 6. Verify the result

```sh
git ls-remote origin refs/heads/main     # must equal $SHA
git fetch origin main:main               # fast-forward local main (skip if
                                         # main is checked out elsewhere; then
                                         # just git fetch origin)
gh run list -R null-hype/yoars-checks --workflow checks --branch main \
  --commit "$SHA" --json databaseId,status,conclusion
```

Report the merged commit, the CI run that gated it, and the `checks` run that
starts on `main`. Leave the feature branch in place (the repo does not delete
branches on merge).
