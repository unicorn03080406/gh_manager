#!/usr/bin/env bash
# Builds ghm + ghmctl for Linux and packages dist/ghm-linux-<arch>.tar.gz.
# Run on Linux with: build-essential libgtk-3-dev libwebkit2gtk-4.1-dev
# (or from any OS with Docker: scripts/build-linux-docker.sh).
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-1.0.0}"
ARCH="$(go env GOARCH)"
OUT="dist/ghm-linux-$ARCH"
rm -rf "$OUT" && mkdir -p "$OUT/icons"

TAGS="desktop,production"
if pkg-config --exists webkit2gtk-4.1 2>/dev/null; then TAGS="$TAGS,webkit2_41"; fi

CGO_ENABLED=1 go build -trimpath -tags "$TAGS" -ldflags "-s -w" -o "$OUT/ghm" .
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "$OUT/ghmctl" ./cmd/ghmctl

cp build/linux/ghm-*.png "$OUT/icons/"
cp build/icon.svg "$OUT/icons/ghm.svg"
cp packaging/linux/ghm.desktop packaging/linux/install.sh "$OUT/"
chmod +x "$OUT/install.sh" "$OUT/ghm" "$OUT/ghmctl"

tar -C dist -czf "dist/ghm-linux-$ARCH.tar.gz" "ghm-linux-$ARCH"
echo "built dist/ghm-linux-$ARCH.tar.gz (version $VERSION, tags $TAGS)"
