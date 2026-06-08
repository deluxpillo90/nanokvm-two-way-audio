#!/bin/sh
# NanoKVM Two-Way Audio - one-line installer. Run ON the NanoKVM:
#   curl -sSL https://raw.githubusercontent.com/deluxpillo90/nanokvm-two-way-audio/main/get.sh | sh
set -e
URL="https://github.com/deluxpillo90/nanokvm-two-way-audio/releases/latest/download/nanokvm-audio-pkg.zip"
TMP="/tmp/nanokvm-audio-install"

echo "== NanoKVM Two-Way Audio - downloading latest release =="
command -v curl  >/dev/null 2>&1 || { echo "ERROR: curl not found";  exit 1; }
command -v unzip >/dev/null 2>&1 || { echo "ERROR: unzip not found"; exit 1; }

rm -rf "$TMP"; mkdir -p "$TMP"
curl -fsSL -o "$TMP/pkg.zip" "$URL"
unzip -o -q "$TMP/pkg.zip" -d "$TMP" || true
[ -f "$TMP/install.sh" ] || { echo "ERROR: install.sh not found after unzip"; exit 1; }
sh "$TMP/install.sh"
