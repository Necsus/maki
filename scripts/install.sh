#!/bin/sh
# Release template. Only the script attached to a release has a trust anchor.
set -eu
umask 077
tag='@TAG@'
cert='@CERT@'
fail() { printf '%s\n' "maki: $*" >&2; exit 1; }
case "$tag" in v*) ;; *) fail 'Download install.sh from an official Maki release.' ;; esac
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) fail 'Unsupported OS.' ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail 'Unsupported CPU.' ;;
esac
bin="$HOME/.local/bin"
target="$bin/maki"
if [ -e "$target" ] || [ -L "$target" ]; then
  fail "Already installed. Use $target update."
fi
mkdir -p "$bin"
tmp=$(mktemp -d "$bin/.maki-install.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM HUP
base="https://github.com/necsus/maki/releases/download/$tag"
archive="maki_${tag#v}_${os}_${arch}.tar.gz"
fetch() {
  curl -fsSL --proto '=https' --proto-redir '=https' --connect-timeout 10 --max-time 180 \
    --max-filesize "$2" -o "$tmp/$1" "$base/$1"
}
printf 'Installing Maki %s (%s/%s)…\n' "$tag" "$os" "$arch"
printf '%s' "$cert" | openssl base64 -d -A > "$tmp/cert.der"
openssl x509 -inform DER -in "$tmp/cert.der" -pubkey -noout > "$tmp/public.pem"
fetch checksums.txt 32768
fetch checksums.txt.sig 4096
openssl dgst -sha256 -verify "$tmp/public.pem" -signature "$tmp/checksums.txt.sig" "$tmp/checksums.txt"
expected=$(awk -v file="$archive" '$2 == file && NF == 2 {print $1}' "$tmp/checksums.txt")
[ "${#expected}" -eq 64 ] || fail 'Missing or ambiguous checksum.'
fetch "$archive" 67108864
actual=$(openssl dgst -sha256 -r "$tmp/$archive")
[ "${actual%% *}" = "$expected" ] || fail 'Invalid archive checksum.'
contents=$(tar -tzf "$tmp/$archive") || fail 'Unable to list archive contents.'
[ "$contents" = maki ] || fail 'Unexpected archive contents.'
tar -xOzf "$tmp/$archive" maki > "$tmp/maki"
chmod 700 "$tmp/maki"
info=$("$tmp/maki" --version) || fail 'Unexpected binary version or platform.'
case "$info" in
  "Maki $tag "*" $os/$arch") ;;
  *) fail 'Unexpected binary version or platform.' ;;
esac
# Link by basename in the parent directory, without overwriting or descending into a new target.
ln "$tmp/maki" "$bin/"
printf 'Installed %s\n' "$target"
# Maki config files
config="$HOME/.maki"
mkdir -p "$config"
if [ ! -e "$config/AGENTS.md" ]; then
  : > "$config/AGENTS.md"
fi
settings="$config/settings.json"
if [ ! -e "$settings" ] && [ ! -L "$settings" ]; then
  printf '{}\n' > "$settings"
  chmod 600 "$settings"
fi
# /Maki config files
case ":$PATH:" in
  *":$bin:"*|*":$bin/:"*) ;;
  *)
    line='case ":$PATH:" in *":$HOME/.local/bin:"*|*":$HOME/.local/bin/:"*) ;; *) export PATH="$HOME/.local/bin:$PATH" ;; esac'
    case "${SHELL:-}" in
      */zsh) profile="${ZDOTDIR:-$HOME}/.zshrc" ;;
      */bash) profile="$HOME/.bashrc"; if [ "$os" = darwin ]; then profile="$HOME/.bash_profile"; fi ;;
      *) printf 'Add %s to PATH before running maki.\n' "$bin"; exit 0 ;;
    esac
    if ! grep -Fqx "$line" "$profile" 2>/dev/null; then
      printf '\n%s\n' "$line" >> "$profile"
    fi
    printf 'Open a new terminal or run: export PATH="$HOME/.local/bin:$PATH"\n'
    ;;
esac
