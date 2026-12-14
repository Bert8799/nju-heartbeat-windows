#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")"
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H=windowsgui -s -w" -o dist/nju-heartbeat.exe ./cmd/nju-heartbeat
