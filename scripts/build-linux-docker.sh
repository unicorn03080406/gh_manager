#!/usr/bin/env bash
# Builds the Linux package inside Docker, from Windows, macOS or Linux.
# Usage: scripts/build-linux-docker.sh [amd64|arm64]
set -euo pipefail
cd "$(dirname "$0")/.."
ARCH="${1:-amd64}"
MSYS_NO_PATHCONV=1 docker run --rm --platform "linux/$ARCH" \
  -v "$(pwd):/src" -w /src \
  -v ghm-gomod:/go/pkg/mod -v "ghm-gocache-$ARCH:/root/.cache/go-build" \
  golang:1.27-bookworm bash -c '
    set -e
    apt-get update -qq
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
      build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev >/dev/null
    git config --global --add safe.directory /src
    bash scripts/build-linux.sh
  '
