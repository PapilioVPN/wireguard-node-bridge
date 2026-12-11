#!/usr/bin/env bash
set -euo pipefail
binary=$(realpath "${1:?pass the WireGuard Node executable}")
test -x "$binary"
export GOWORK=off
exec unshare --user --map-root-user --net env WIREGUARD_NATIVE_NAMESPACE=1 \
  WIREGUARD_NODE_TEST_BINARY="$binary" go test -race -count=1 -v ./integration
