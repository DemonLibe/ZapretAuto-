#!/bin/sh
# Сборка ZapretAuto.exe (нужен Go 1.22+). Версия: VERSION=v1.0.1 ./build.sh
# Иконка, манифест и сведения о версии берутся из winres/ (go install github.com/tc-hib/go-winres@v0.3.3).
set -e
VERSION="${VERSION:-dev}"
NUM=$(echo "$VERSION" | sed -n 's/^v\{0,1\}\([0-9][0-9.]*\).*/\1/p')
WINRES=$(command -v go-winres || echo "$(go env GOPATH)/bin/go-winres")
if [ -x "$WINRES" ]; then
  "$WINRES" make --in winres/winres.json --arch amd64 --product-version "${NUM:-0.0.0}" --file-version "${NUM:-0.0.0}"
fi
case "${1:-installer}" in
  installer)
    OUTPUT=ZapretAuto.exe
    EDITION_FLAGS="-H windowsgui"
    ;;
  portable)
    OUTPUT=ZapretAuto-Portable.exe
    EDITION_FLAGS="-H windowsgui -X main.edition=portable"
    ;;
  *)
    echo "Использование: $0 [installer|portable]" >&2
    exit 2
    ;;
esac
GOOS=windows GOARCH=amd64 go build -tags "${GO_TAGS:-}" -trimpath -ldflags "-s -w $EDITION_FLAGS -X main.appVersion=$VERSION" -o "$OUTPUT" .
