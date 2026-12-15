#!/bin/sh
# Build the DiscoRead helper for every platform and package the plugin.
# Usage: ./build.sh <discord application id>
set -eu
cd "$(dirname "$0")"
root=$(pwd)
id="${1:-}"
out=dist
rm -rf "$out" && mkdir -p "$out"

for target in darwin/arm64:macos-arm64 darwin/amd64:macos-x64 windows/amd64:windows-x64.exe \
              windows/arm64:windows-arm64.exe linux/amd64:linux-x64 linux/arm64:linux-arm64; do
  platform=${target%%:*}
  name=${target#*:}
  case "$name" in
    *.exe)
      (cd companion && CGO_ENABLED=0 GOOS=${platform%/*} GOARCH=${platform#*/} \
        go build -trimpath -ldflags "-s -w -X main.DefaultClientID=$id" -o "../$out/discoread-$name" .) ;;
    *)
      # Zipped, so the file stays runnable after a browser download.
      tmp=$(mktemp -d)
      (cd companion && CGO_ENABLED=0 GOOS=${platform%/*} GOARCH=${platform#*/} \
        go build -trimpath -ldflags "-s -w -X main.DefaultClientID=$id" -o "$tmp/discoread" .)
      (cd "$tmp" && zip -q "$root/$out/discoread-$name.zip" discoread)
      rm -rf "$tmp" ;;
  esac
done

zip -qr "$out/discoread.koplugin.zip" discoread.koplugin
echo "Built into $out/"
