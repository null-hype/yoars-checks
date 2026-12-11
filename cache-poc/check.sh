#!/bin/sh
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/cache-poc.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT

POC_PAYLOAD=names pkl eval -f json plan.pkl > "$tmp/base.json"
POC_PAYLOAD=names-and-git pkl eval -f json plan.pkl > "$tmp/edit.json"
jq -es '
  .[0] == {verifySplit: ["fixture-a", "fixture-b"],
           buildPayload: {after: "verifySplit", spec: "names"}}
  and .[1] == (.[0] | .buildPayload.spec = "names-and-git")
' "$tmp/base.json" "$tmp/edit.json" >/dev/null
echo "Pkl: payload edit leaves the split and dependency unchanged"

# Cold inputs without pruning the shared engine cache.
nonce=$(basename "$tmp")
run() {
  phase=$1
  vars=$(jq -c --arg nonce "$nonce" '{
    split: ($nonce + ":" + (.verifySplit | join(","))),
    payload: .buildPayload.spec
  }' "$2")
  if ! NO_COLOR=1 dagger -M --progress=plain query --var-json "$vars" \
    > "$tmp/$phase.json" 2> "$tmp/$phase.trace" <<'GRAPHQL'
query($split: String!, $payload: String!) {
  directory {
    withNewFile(path: "verify-split", contents: $split) {
      split: file(path: "verify-split") { contents }
      withNewFile(path: "build-payload", contents: $payload) {
        payload: file(path: "build-payload") { contents }
      }
    }
  }
}
GRAPHQL
  then
    cat "$tmp/$phase.trace" >&2
    return 1
  fi
  jq -e --argjson vars "$vars" '
    .directory.withNewFile |
    .split.contents == $vars.split and
    .withNewFile.payload.contents == $vars.payload
  ' "$tmp/$phase.json" >/dev/null
}

assert_span() {
  if ! awk -v step="$2" -v expected="$3" '
    index($0, "withNewFile " step " (") { spans[$1] = 1 }
    ($1 in spans) && index($0, "Directory.withNewFile " expected " [") { ok = 1 }
    END { exit !ok }
  ' "$tmp/$1.trace"; then
    cat "$tmp/$1.trace" >&2
    echo "Expected $1/$2: $3" >&2
    return 1
  fi
}

run cold "$tmp/base.json"
run warm "$tmp/base.json"
run edited "$tmp/edit.json"
assert_span cold verify-split DONE
assert_span cold build-payload DONE
assert_span warm verify-split CACHED
assert_span warm build-payload CACHED
assert_span edited verify-split CACHED
assert_span edited build-payload DONE
printf '%s\n' \
  '         verify-split  build-payload' \
  'cold     DONE          DONE' \
  'warm     CACHED        CACHED' \
  'edited   CACHED        DONE'
