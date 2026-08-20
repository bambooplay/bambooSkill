#!/bin/sh
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
OS_NAME=$(uname -s)
ARCH_NAME=$(uname -m)

case "$OS_NAME:$ARCH_NAME" in
  Darwin:arm64|Darwin:aarch64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-darwin-arm64"
    ;;
  Darwin:x86_64|Darwin:amd64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-darwin-amd64"
    ;;
  Linux:arm64|Linux:aarch64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-linux-arm64"
    ;;
  Linux:x86_64|Linux:amd64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-linux-amd64"
    ;;
  MINGW*:x86_64|MSYS*:x86_64|CYGWIN*:x86_64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-windows-amd64.exe"
    ;;
  MINGW*:arm64|MSYS*:arm64|CYGWIN*:arm64|MINGW*:aarch64|MSYS*:aarch64|CYGWIN*:aarch64)
    BINARY="$SCRIPT_DIR/bin/bamboo-image-windows-arm64.exe"
    ;;
  *)
    echo "Unsupported platform: $OS_NAME $ARCH_NAME" >&2
    exit 2
    ;;
esac

if [ ! -f "$BINARY" ]; then
  echo "Bundled Bamboo Image binary is missing: $BINARY" >&2
  exit 2
fi

exec "$BINARY" "$@"
