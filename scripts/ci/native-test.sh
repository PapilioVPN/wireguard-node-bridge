#!/usr/bin/env bash
set -euo pipefail
binary=$(realpath "${1:?pass the WireGuard Node executable}")
test -x "$binary"
export GOWORK=off
exec unshare --user --map-root-user --net env WG_NODE_NATIVE=1 \
  WG_NODE_TEST_BINARY="$binary" go test -race -v -count=1 ./integration
