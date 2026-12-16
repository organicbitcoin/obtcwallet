#!/usr/bin/env bash
# Build a self-contained, locally signed app for the current Mac.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd -P)"
node="$root/../obtcd"
ref=""
test_app=false
usage="usage: $0 [--node /path/to/obtcd] [--node-ref origin/master] [--test]"
while (($#)); do
    case "$1" in
        --node) node="${2:?expected node source directory}"; shift 2 ;;
        --node-ref) ref="${2:?expected local Git revision}"; shift 2 ;;
        --test) test_app=true; shift ;;
        --help|-h) echo "$usage"; exit 0 ;;
        *) echo "$usage" >&2; exit 2 ;;
    esac
done
[[ "$(uname -s)" == Darwin ]] || { echo "Run on macOS with Apple Command Line Tools" >&2; exit 1; }
[[ -f "$node/go.mod" ]] || { echo "Missing obtcd. Use --node /path/to/obtcd" >&2; exit 1; }
node="$(cd "$node" && pwd -P)"
cd "$root"
mkdir -p dist
work="$(mktemp -d "$root/dist/.mac-build.XXXXXX")"
trap 'rm -rf "$work"' EXIT
if [[ -n "$ref" ]]; then
    revision="$(git -C "$node" rev-parse --verify --end-of-options "$ref^{commit}")"
    echo "Using obtcd $revision"
    mkdir "$work/obtcd"
    git -C "$node" archive "$revision" | tar -xf - -C "$work/obtcd"
    node="$work/obtcd"
fi
app="$work/OBTC Wallet.app"
target="$root/dist/OBTC Wallet.app"
mac="$root/desktop/macos"
contents="$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Helpers" "$contents/Resources" "$work/Icon.iconset"

# Keep the node and the wallet on the same chain parameters, without
# editing go.mod or switching branches in the sibling checkout.
echo "Building wallet engine and OBTC node"
export GOWORK=off
(cd "$work" && go work init "$root" "$node")
GOWORK="$work/go.work" go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" \
    -o "$contents/Helpers/wallet-engine" ./cmd/walletdesktop
go build -C "$node" -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" \
    -o "$contents/Helpers/obtcd" .

echo "Building SwiftUI app"
arch="$(uname -m)"
xcrun swiftc -swift-version 6 -parse-as-library -O -whole-module-optimization \
    -target "$arch-apple-macosx14.0" "$mac"/Sources/OBTCWallet/*.swift \
    -o "$contents/MacOS/OBTCWallet"
xcrun swift "$mac/BuildIcon.swift" "$work/Icon.iconset"
iconutil -c icns "$work/Icon.iconset" -o "$contents/Resources/OBTCWallet.icns"
cp "$mac/Info.plist" "$contents/Info.plist"
plutil -lint "$contents/Info.plist"

for helper in wallet-engine obtcd; do
    codesign --force --sign - --timestamp=none --identifier "org.organicbitcoin.wallet.$helper" \
        "$contents/Helpers/$helper"
done
codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict --deep --verbose=2 "$app"

if "$test_app"; then
    echo "Testing with the bundled helpers and disposable local chains"
    GOWORK="$work/go.work" OBTC_DESKTOP_NODE="$contents/Helpers/obtcd" \
        go test -buildvcs=false -mod=readonly -count=1 -timeout=10m ./cmd/walletdesktop

    developer="$(xcode-select --print-path)"
    frameworks="$developer/Library/Developer/Frameworks"
    swift_args=(test --package-path "$mac")
    if [[ "$developer" == */CommandLineTools && -d "$frameworks/Testing.framework" ]]; then
        # Standalone Command Line Tools install Swift Testing outside the
        # default search paths and may retain an older private manifest
        # interface. Use the installed public interface without editing it.
        lib="$developer/usr/lib/swift"
        api="$lib/pm/ManifestAPI"
        if [[ -f "$api/PackageDescription.swiftmodule/$arch-apple-macos.private.swiftinterface" &&
              -f "$api/PackageDescription.swiftmodule/$arch-apple-macos.swiftinterface" ]]; then
            export SWIFTPM_CUSTOM_LIBS_DIR="$work/pm"
            manifest="$work/pm/ManifestAPI"
            mkdir -p "$manifest/PackageDescription.swiftmodule"
            cp "$api/PackageDescription.swiftmodule/$arch-apple-macos.swiftinterface" \
                "$manifest/PackageDescription.swiftmodule/"
            ln -s "$api/libPackageDescription.dylib" "$manifest/"
        fi
        swift_args+=(--enable-swift-testing --disable-xctest
            -Xswiftc "-F$frameworks"
            -Xswiftc -plugin-path -Xswiftc "$lib/host/plugins/testing"
            -Xlinker "-F$frameworks" -Xlinker -rpath -Xlinker "$frameworks"
            -Xlinker -rpath -Xlinker "$developer/Library/Developer/usr/lib")
    fi
    OBTC_DESKTOP_ENGINE="$contents/Helpers/wallet-engine" xcrun swift "${swift_args[@]}"
fi

if [[ -e "$target" || -L "$target" ]]; then
    if [[ -L "$target" || ! -f "$target/Contents/Info.plist" ]] ||
        [[ "$(plutil -extract CFBundleIdentifier raw "$target/Contents/Info.plist")" != org.organicbitcoin.wallet.desktop ]]; then
        echo "Refusing to replace unrelated path $target" >&2
        exit 1
    fi
    mv "$target" "$work/previous.app"
fi
mv "$app" "$target"
echo "Built $target"
