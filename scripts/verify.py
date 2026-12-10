"""Check a rebuilt workspace against the corpus. Exit 0 only if it holds.

    python3 -I verify.py <run-dir> <companion-dir> <cut-iso> <rebuilt-dir>

  - a file first written after the cut must be absent;
  - a file no role wrote after the cut must byte-match every role's clone of it
    (its final state is its state at the cut);
  - acceptance.py must be the harness's acceptance_<task>.py.
Prints one line per finding; the last line is the verdict.
"""
import filecmp, glob, json, os, sys

run, comp, cut, built = sys.argv[1:5]
task = json.load(open(os.path.join(run, "run_manifest.json")))["run"]["task"]
first, last = {}, {}
for p in glob.glob(os.path.join(run, "session-*.jsonl")):
    for line in open(p):
        x = json.loads(line)
        if x["type"] == "message" and x["message"]["role"] == "assistant":
            for c in x["message"]["content"]:
                if c["type"] == "toolCall" and c["name"] in ("write", "edit") and "path" in c["arguments"]:
                    name = os.path.relpath(c["arguments"]["path"], "/work/app")
                    first[name] = min(first.get(name, x["timestamp"]), x["timestamp"])
                    last[name] = max(last.get(name, x["timestamp"]), x["timestamp"])

bad = []
have = {os.path.relpath(p, built) for p in glob.glob(os.path.join(built, "**", "*"), recursive=True) if os.path.isfile(p)}
for name, ts in sorted(first.items()):
    if ts >= cut and name in have:
        bad.append(f"{name} is present but was first written after the cut ({ts[11:19]})")
for name in sorted(have):
    if last.get(name, "") >= cut:
        print(f"skip   {name}: changed after the cut, so its clone isn't its state at the cut")
        continue
    for clone in sorted(glob.glob(os.path.join(run, "clones", "*", name))):
        role = clone.split(os.sep)[-2]
        if filecmp.cmp(os.path.join(built, name), clone, shallow=False):
            print(f"match  {name} == clones/{role}/{name}")
        else:
            bad.append(f"{name} differs from clones/{role}/{name}")
acc = os.path.join(comp, "harness", f"acceptance_{task}.py")
if not filecmp.cmp(os.path.join(built, "acceptance.py"), acc, shallow=False):
    bad.append(f"acceptance.py is not harness/acceptance_{task}.py")
else:
    print(f"match  acceptance.py == harness/acceptance_{task}.py")
for b in bad:
    print("FAIL  ", b)
print("VERDICT", "fail" if bad else "pass")
sys.exit(1 if bad else 0)
