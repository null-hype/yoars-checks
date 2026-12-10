# yoars-checks

Dagger checks over the [YOARS corpus](https://zenodo.org/records/23755352)
(Zenodo record 23755352, v1.0.1): recorded runs of small agent teams that
coordinate over a message relay.

## yoars-workspace

Rebuilds a run's shared repository as it stood at a chosen moment (the *cut*)
and checks the rebuild against the corpus.

- `scripts/rebuild.py`: the bootstrap files (`acceptance.py` from the
  companion harness, `SPEC.md` from an agent's read of it), then every `write`
  and `edit` any agent made before the cut, in time order.
- `scripts/verify.py`: a file first written after the cut must be absent; a
  file nobody changed after the cut must byte-match every agent's clone of it;
  `acceptance.py` must be the harness's `acceptance_<task>.py`.

Checks, with defaults for the first case (`deepseek-flash-232735`, cut at
`2026-08-25T23:29:40`):

| Check | Passes when |
|---|---|
| `matches-corpus` | the rebuild at the cut verifies |
| `late-rebuild-is-caught` | a rebuild 3 s after the cut fails verification *because* it holds `backend.py`, first written at 23:29:42 |

```sh
dagger check                  # both, with the defaults
dagger call rebuild --corpus-run <run> --cut <iso-time> export --path ./ws
```

The corpus and the companion source are downloaded from Zenodo at run time
and checked against their published SHA-256 sums (pinned in `main.go`), so
Dagger caches them after the first run.

## Licences

Code here: MIT (see `LICENSE`). The corpus and the companion repository's data
are CC BY 4.0, and its harness code is MIT; they are fetched, not included.
