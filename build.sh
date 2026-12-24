#!/bin/bash

# The web UI is embedded into the binary, so it has to exist before go build.
if [ ! -d ui/html/dist ]; then
  if command -v npm >/dev/null 2>&1; then
    echo "building the web UI (ui/html/dist is missing)..." >&2
    ( cd ui/html && npm ci && npm run build ) || exit 1
  else
    echo "ui/html/dist is missing and npm is not available; install node 20+ or copy a prebuilt dist in place" >&2
    exit 1
  fi
fi

BUILD_TIME=$(date -u +'%Y-%m-%dT%H:%M:%SZ')

GIT_VERSION=$(git describe --tags --abbrev=7 --dirty 2>/dev/null || echo "unknown")

# if arch is amd64 set GOAMD64=v2
if [ "$(uname -m)" == "x86_64" ]; then
  export GOAMD64=v2
fi

go build -a -ldflags="-w -s \
  -X 'main.buildstamp=$BUILD_TIME' \
  -X 'main.gitver=$GIT_VERSION'" \
  "$@"
