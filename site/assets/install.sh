#!/bin/sh
set -eu

DOMAIN="${MDO_DOMAIN:-https://mdo.nechja.io}"
BIN_DIR="${MDO_BIN_DIR:-$HOME/.local/bin}"

while [ $# -gt 0 ]; do
  case "$1" in
    --bin-dir)
      BIN_DIR="$2"
      shift 2
      ;;
    --help|-h)
      printf "Usage: install.sh [--bin-dir DIR]\n"
      exit 0
      ;;
    *)
      printf "Unknown option: %s\n" "$1" >&2
      exit 1
      ;;
  esac
done

case "$(uname -s)" in
  Linux) OS=linux ;;
  Darwin)
    printf "Error: no macOS build yet.\n" >&2
    exit 1
    ;;
  *)
    printf "Error: no mdo build for %s. On Windows use: irm %s/install.ps1 | iex\n" "$(uname -s)" "$DOMAIN" >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *)
    printf "Error: no mdo build for %s.\n" "$(uname -m)" >&2
    exit 1
    ;;
esac

FILE="mdo-$OS-$ARCH.gz"

fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$2" "$1"
  else
    printf "Error: curl or wget is required.\n" >&2
    exit 1
  fi
}

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

fetch "$DOMAIN/SHA256SUMS" "$TMP_DIR/SHA256SUMS"
EXPECTED="$(awk -v f="$FILE" '$2 == f {print $1}' "$TMP_DIR/SHA256SUMS")"
if [ -z "$EXPECTED" ]; then
  printf "Error: %s is not published yet.\n" "$FILE" >&2
  exit 1
fi

fetch "$DOMAIN/latest.json" "$TMP_DIR/latest.json" 2>/dev/null || true
VERSION="$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$TMP_DIR/latest.json" 2>/dev/null | head -n 1)"

printf "Downloading mdo %s (%s)...\n" "${VERSION:-latest}" "$FILE"
fetch "$DOMAIN/$FILE" "$TMP_DIR/mdo.gz"

if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "$TMP_DIR/mdo.gz" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL="$(shasum -a 256 "$TMP_DIR/mdo.gz" | awk '{print $1}')"
else
  printf "Error: sha256sum or shasum is required to verify the download.\n" >&2
  exit 1
fi

if [ "$ACTUAL" != "$EXPECTED" ]; then
  printf "Error: SHA-256 mismatch!\n  Expected: %s\n  Actual:   %s\n" "$EXPECTED" "$ACTUAL" >&2
  exit 1
fi

gunzip -c "$TMP_DIR/mdo.gz" > "$TMP_DIR/mdo"
mkdir -p "$BIN_DIR"
chmod 0755 "$TMP_DIR/mdo"
mv -f "$TMP_DIR/mdo" "$BIN_DIR/mdo"
printf "Installed %s/mdo\n" "$BIN_DIR"

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *)
    printf "\nNote: %s is not in your PATH. Add it with:\n  export PATH=\"%s:\$PATH\"\n" "$BIN_DIR" "$BIN_DIR"
    ;;
esac
