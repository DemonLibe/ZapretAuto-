#!/bin/sh
# Build the independent sing-box process with TUN, WireGuard and Reality support.
set -eu
export VERSION="${VERSION:-v3.0.0-alpha.1}"
export GO_TAGS=bundled
unset GOBIN
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" \
  -tags with_wireguard,with_utls,with_gvisor github.com/sagernet/sing-box/cmd/sing-box@v1.12.25
bin="$(go env GOPATH)/bin"
if [ "$(go env GOHOSTOS)_$(go env GOHOSTARCH)" != windows_amd64 ]; then
  bin="$bin/windows_amd64"
fi
cp "$bin/sing-box.exe" internal/features/vpn/sing-box.exe
./build.sh installer
./build.sh portable
