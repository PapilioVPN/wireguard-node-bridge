#!/usr/bin/env bash
set -euo pipefail

root=$(git rev-parse --show-toplevel)
destination=${1:?pass a fresh fixture directory}
mkdir -p "$destination"
cd "$destination"

read -r tag revision digest < "$root/scripts/ci/node-release.txt"
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && $revision =~ ^[0-9a-f]{40}$ && $digest =~ ^[0-9a-f]{64}$ ]]
version=${tag#v}
archive="wireguard-node-$version-linux-amd64-native.tar.gz"
base=https://github.com/PapilioVPN/wireguard-node/releases/download/$tag

curl -fsSL --retry 2 --max-time 120 "$base/$archive" -o "$archive"
printf '%s  %s\n' "$digest" "$archive" | sha256sum --strict -c
tar -xzf "$archive"
(cd wireguard-node && sha256sum --strict -c MANIFEST.sha256)
test "$(wireguard-node/bin/wireguard-node -version)" = "$version"
curl -fsSL --retry 2 --max-time 30 \
  "https://raw.githubusercontent.com/PapilioVPN/wireguard-node/$revision/internal/grpcapi/nodev1/wireguard_node.proto" |
  cmp - "$root/internal/grpcapi/nodev1/wireguard_node.proto"
