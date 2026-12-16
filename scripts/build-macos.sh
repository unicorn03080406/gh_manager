#!/usr/bin/env bash
# Builds a universal (Apple silicon + Intel) ghm.app and ghmctl on macOS and
# packages dist/ghm-macos-universal.zip. Needs Go and the Xcode Command Line
# Tools (xcode-select --install).
#
# The app is ad-hoc signed, not notarized: the first time, right-click it in
# Finder and choose Open (or: xattr -dr com.apple.quarantine /Applications/ghm.app).
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-1.0.0}"
OUT=dist/macos
APP="$OUT/ghm.app"
rm -rf "$OUT" && mkdir -p "$OUT"

export MACOSX_DEPLOYMENT_TARGET=13.0  # Go 1.27 needs macOS 13+
for arch in arm64 amd64; do
  CGO_ENABLED=1 GOOS=darwin GOARCH=$arch \
    CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0 -framework UniformTypeIdentifiers" \
    go build -trimpath -tags desktop,production -ldflags "-s -w" -o "$OUT/ghm-$arch" .
  CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath -ldflags "-s -w" -o "$OUT/ghmctl-$arch" ./cmd/ghmctl
done

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/ghm" "$OUT/ghm-arm64" "$OUT/ghm-amd64"
lipo -create -output "$OUT/ghmctl" "$OUT/ghmctl-arm64" "$OUT/ghmctl-amd64"
rm "$OUT"/ghm-arm64 "$OUT"/ghm-amd64 "$OUT"/ghmctl-arm64 "$OUT"/ghmctl-amd64
cp build/ghm.icns "$APP/Contents/Resources/ghm.icns"
sed "s/__VERSION__/$VERSION/g" packaging/macos/Info.plist > "$APP/Contents/Info.plist"

codesign --force --deep --sign - "$APP"
codesign --force --sign - "$OUT/ghmctl"

(cd "$OUT" && ditto -c -k --keepParent ghm.app ../ghm-macos-universal.zip && zip -q ../ghm-macos-universal.zip ghmctl)
echo "built dist/ghm-macos-universal.zip (ghm.app + ghmctl, version $VERSION)"
