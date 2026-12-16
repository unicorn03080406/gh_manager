#!/usr/bin/env bash
# Regenerates every icon file from build/icon.svg, plus the Windows resources.
set -euo pipefail
cd "$(dirname "$0")/.."
go run ./tools/genicon
cp build/linux/ghm-64.png frontend/dist/favicon.png
sed -e 's/viewBox="[^"]*"/viewBox="92 92 840 840"/' -e 's/ width="1024" height="1024"//' build/icon.svg > frontend/dist/logo.svg
go run github.com/tc-hib/go-winres@latest simply --icon build/icon-full.png --manifest gui \
  --product-name ghm --file-description "ghm - GitHub accounts per folder" \
  --product-version 1.0.0 --file-version 1.0.0 --original-filename ghm.exe
