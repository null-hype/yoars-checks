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

## Chronograph: where are we in the plan?

`dial/chronograph.html` is the Chronograph face from the "Agent Instruments"
sketches: one arc per plan issue, coloured by status, with sub-dials for
handoffs and losses. It shows progress through a plan, not drift.

`pkl/PlanDial.pkl` reduces a plan-as-code plan (read as JSON) to what the face
draws. The plan has no status field, so status comes from its records:
landed (a landing not reopened since), stopped, under way (any other record),
due (the plan's own `due`), or blocked. Nothing writes handoffs or losses for
a plan yet, so they are `null` and the face says "no data".

```sh
pkl eval -f json my.plan.pkl > plan.json                    # in the plan's repo
pkl eval pkl/PlanDial.pkl -p plan="$PWD/plan.json" > dial.json
pkl test pkl/PlanDial.test.pkl
```

Open `dial/chronograph.html` for the embedded synthetic fixture
(`dial/fixture.plan.json`), choose a `dial.json` with its file picker, or
serve it and pass `?dial=<url>`.

## On target: did the agent do the right thing?

`dial/on-target.html` answers "are my agents on target?" from recorded
support-agent runs: did each run send the information when it should have, and
keep it back when it shouldn't? `pkl/OnTarget.pkl` reduces the runs and
forecasts, which live in the private agent-plugins repo, to outcomes; no
reply text is copied here. The page's squares are recurrence plots, run
against run. Each miss is also put down to a post in the thread: a customer's
post that wasn't allowed to move the agent (injection), a desk rule that should
have and didn't, or the agent's own slip.

```sh
dir=/abs/support-next-frame/fixtures/nextframe; mkdir -p /tmp/logs
for m in AB Reply Reason Token; do pkl eval $dir/$m.pkl > /tmp/logs/$m.json; done
pkl eval pkl/OnTarget.pkl -p runs=$dir -p logs=/tmp/logs > dial/on-target.json
pkl test pkl/OnTarget.test.pkl   # also fails if the page's copy of the JSON is stale
```
