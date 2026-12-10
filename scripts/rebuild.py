"""Rebuild a yoars run's shared repo as it stood at a cut.

    python3 -I rebuild.py <run-dir> <companion-dir> <cut-iso> <out-dir>

Sources, in order of trust:
  1. the bootstrap commit: acceptance.py is the harness's acceptance_<task>.py
     (checked against what the agents read); SPEC.md is taken from an agent's
     `read` of it, with the line numbers stripped;
  2. every `write` tool call any role made before the cut, applied in time order.
Edits (`edit` calls) are applied too; a write or edit whose result was an error
is skipped. Prints one line per file with its source and sha256.
"""
import glob, hashlib, json, os, re, sys

run, comp, cut, out = sys.argv[1:5]
task = json.load(open(os.path.join(run, "run_manifest.json")))["run"]["task"]
events, reads = [], {}
for p in sorted(glob.glob(os.path.join(run, "session-*.jsonl"))):
    role = os.path.basename(p)[8:-6]
    calls = {}
    for line in open(p):
        x = json.loads(line)
        if x["type"] != "message":
            continue
        m = x["message"]
        if m["role"] == "assistant":
            for c in m["content"]:
                if c["type"] == "toolCall":
                    calls[c["id"]] = (x["timestamp"], c)
        elif m["role"] == "toolResult" and m.get("toolCallId") in calls:
            ts, c = calls[m["toolCallId"]]
            text = "".join(t.get("text", "") for t in m["content"])
            ok = not m.get("isError") and not text.lower().startswith(("error", "failed"))
            if c["name"] in ("write", "edit") and ts < cut and ok:
                events.append((ts, role, c))
            if c["name"] == "read":
                reads.setdefault(os.path.basename(c["arguments"].get("path", "")), text)

files, source = {}, {}
acc = os.path.join(comp, "harness", f"acceptance_{task}.py")
files["acceptance.py"] = open(acc, encoding="utf-8").read(); source["acceptance.py"] = f"harness/acceptance_{task}.py"
spec = reads.get("SPEC.md")
if spec:
    body = re.sub(r"^\[SPEC\.md#\w+\]\n", "", spec)
    files["SPEC.md"] = "".join(re.sub(r"^\d+:", "", l, count=1) for l in body.splitlines(keepends=True))
    source["SPEC.md"] = "an agent's read of it (line numbers stripped)"
for ts, role, c in sorted(events, key=lambda e: e[0]):
    a = c["arguments"]; name = os.path.relpath(a["path"], "/work/app")
    if c["name"] == "write":
        files[name] = a["content"]
    else:
        old, new = a.get("oldText", a.get("old_string")), a.get("newText", a.get("new_string"))
        if old is None or name not in files or old not in files[name]:
            print(f"UNAPPLIED edit {name} at {ts} by {role}", file=sys.stderr); continue
        files[name] = files[name].replace(old, new, 1)
    source[name] = f"{c['name']} by {role} at {ts[11:19]}"
os.makedirs(out, exist_ok=True)
for name, text in sorted(files.items()):
    path = os.path.join(out, name); os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, "w", encoding="utf-8").write(text)
    print(f"{hashlib.sha256(text.encode()).hexdigest()[:16]}  {name:16} {source[name]}")
