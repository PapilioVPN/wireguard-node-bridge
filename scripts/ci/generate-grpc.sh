#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
schema=internal/grpcapi/nodev1
mapping=Mwireguard_node.proto=github.com/PapilioVPN/wireguard-node-bridge/internal/grpcapi/nodev1
protoc -I "$schema" --go_out="paths=source_relative,$mapping:$schema" \
  --go-grpc_out="paths=source_relative,$mapping:$schema" "$schema/wireguard_node.proto"
