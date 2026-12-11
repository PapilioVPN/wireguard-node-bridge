#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
binary=$(realpath "${1:?pass the WireGuard Node executable}")
tag=${2:-}
module=github.com/PapilioVPN/wireguard-node-bridge
workspace=$(mktemp -d)
pid=
cleanup() {
  if [[ -n $pid ]]; then kill -TERM "$pid" 2>/dev/null || true; wait "$pid" || true; fi
  find "$workspace" -depth -delete
}
trap cleanup EXIT
export GOWORK=off
go_version=$(cd "$root" && go list -m -f '{{.GoVersion}}')
cd "$workspace"
go mod init example.test/wireguard-client
go mod edit "-go=$go_version"
if [[ -n $tag ]]; then
  for ((attempt=1; ; attempt++)); do
    if go get "$module/bridge@$tag"; then break; fi
    if (( attempt == 5 )); then exit 1; fi
    sleep "$((attempt * 3))"
  done
else
  go mod edit "-require=$module@v0.0.0" "-replace=$module=$root"
fi
awk '/^```go$/{body=1; next} body && /^```$/{exit} body' "$root/README.md" > main.go
go mod tidy
if [[ -n $tag ]]; then
  test "$(go list -m -f '{{.Version}} {{if .Replace}}replaced{{else}}original{{end}}' "$module")" = "$tag original"
fi
go build -o consumer .
"$binary" -socket "$workspace/node.sock" -grpc-socket "$workspace/grpc.sock" > node.log 2>&1 &
pid=$!
for ((attempt=0; attempt<100; attempt++)); do
  if [[ -S node.sock && -S grpc.sock ]]; then break; fi
  if ! kill -0 "$pid" 2>/dev/null; then break; fi
  sleep .05
done
if [[ ! -S node.sock || ! -S grpc.sock ]]; then
  cat node.log >&2
  exit 1
fi
printf 'Node version: %s\nInterface started: false\n' "$("$binary" -version)" > expected
WIREGUARD_NODE_SOCKET="$workspace/node.sock" ./consumer | tee observed
cmp expected observed
