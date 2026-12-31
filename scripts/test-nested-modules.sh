#!/usr/bin/env bash
# Test wallet submodules against this checkout and the sibling OBTC node.
# Keep the release and root-module dependency graph untouched.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd -P)"
if [[ ! -f "$root/../obtcd/go.mod" ]]; then
    echo "Expected the sibling obtcd checkout at $root/../obtcd" >&2
    exit 1
fi
node="$(cd "$root/../obtcd" && pwd -P)"
modules=(wallet/txauthor wallet/txrules wallet/txsizes walletdb wtxmgr)
sources=("$root" "$node")
targets=()
for module in "${modules[@]}"; do
    sources+=("$root/$module")
    targets+=("./$module/...")
done

work="$(mktemp -d)"
work="$(cd "$work" && pwd -P)"
trap 'rm -f "$work/go.work" "$work/go.work.sum"; rmdir "$work"' EXIT
(cd "$work" && GOWORK=off go work init "${sources[@]}")
export GOWORK="$work/go.work"
cd "$root"

# The signing module requires OBTC-specific txscript APIs. The transaction
# manager imports the parent wallet's build package.
[[ "$(go list -m -f '{{.Dir}}' github.com/btcsuite/btcd)" == "$node" ]]
[[ "$(go list -m -f '{{.Dir}}' github.com/btcsuite/btcwallet)" == "$root" ]]
go test -mod=readonly -count=1 "${targets[@]}"
