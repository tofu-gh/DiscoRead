#!/bin/sh
# Installs the DiscoRead helper on macOS or Linux and sets it to run in the
# background:
#   curl -fsSL https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.sh | sh
# It downloads the newest release from GitHub, checks it against the
# release's SHA256SUMS.txt, and runs "discoread -install". Running it again
# updates DiscoRead and keeps your pairings.
# DISCOREAD_VERSION=v0.1.7 picks a release.
set -eu

repo=tofu-gh/DiscoRead

fail() { printf 'DiscoRead install: %s\n' "$*" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

case "$(uname -s)" in
  Darwin) os=macos ;;
  Linux) os=linux ;;
  *) fail "this script is for macOS and Linux. On Windows, see the README." ;;
esac
case "$(uname -m)" in
  arm64 | aarch64) arch=arm64 ;;
  x86_64 | amd64) arch=x64 ;;
  *) fail "no DiscoRead download for $(uname -m) yet." ;;
esac
asset="discoread-$os-$arch.zip"

have curl || fail "curl is needed."

tag="${DISCOREAD_VERSION:-}"
if [ -z "$tag" ]; then
  # Newest release, betas included. Drafts aren't visible without signing in.
  tag=$(curl -fsSL "https://api.github.com/repos/$repo/releases?per_page=1" |
    sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
  [ -n "$tag" ] || fail "couldn't find the newest release on GitHub."
fi
case "$tag" in v[0-9]*.[0-9]*.[0-9]*) ;; *) fail "unexpected release name: $tag" ;; esac

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t discoread)
trap 'rm -rf "$tmp"' EXIT INT TERM
base="https://github.com/$repo/releases/download/$tag"

printf 'Downloading DiscoRead %s for %s…\n' "$tag" "$os"
curl -fsSL -o "$tmp/$asset" "$base/$asset" || fail "download failed: $base/$asset"
curl -fsSL -o "$tmp/SHA256SUMS.txt" "$base/SHA256SUMS.txt" || fail "couldn't download SHA256SUMS.txt"

expected=$(awk -v f="$asset" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS.txt")
if have sha256sum; then
  actual=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
elif have shasum; then
  actual=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
else
  fail "sha256sum or shasum is needed to check the download."
fi
[ -n "$expected" ] && [ "$expected" = "$actual" ] || fail "the download doesn't match SHA256SUMS.txt, so it wasn't installed."

if have unzip; then
  unzip -q "$tmp/$asset" -d "$tmp/x"
elif have python3; then
  python3 -I -m zipfile -e "$tmp/$asset" "$tmp/x"
elif have bsdtar; then
  mkdir -p "$tmp/x" && bsdtar -xf "$tmp/$asset" -C "$tmp/x"
else
  fail "unzip is needed (for example: sudo apt install unzip)."
fi
chmod 755 "$tmp/x/discoread"

# Piped into sh, stdin is this script, so questions go to the terminal.
if [ -t 1 ] && (exec </dev/tty) 2>/dev/null; then
  "$tmp/x/discoread" -install </dev/tty
else
  "$tmp/x/discoread" -install
fi
