#!/bin/bash
# Rassemble dans un fichier zip ce qu'il faut pour préparer les radios depuis Windows.
set -euo pipefail
cd "$(dirname "$0")"
APK=${APK:-../app/build/outputs/apk/debug/app-debug.apk}
KIT=../build/PoC-Pro-Windows

rm -rf "$KIT" "$KIT.zip"
mkdir -p "$KIT"
cp "$APK" "$KIT/PoC-Pro.apk"
# Fins de ligne de Windows, et BOM sans lequel PowerShell 5 lit mal les accents.
for f in preparer-radio.ps1 preparer-radio.cmd LISEZMOI.txt; do
  { [ "$f" = preparer-radio.cmd ] || printf '\xef\xbb\xbf'; sed $'s/$/\r/' "$f"; } > "$KIT/$f"
done
cd "$(dirname "$KIT")" && zip -qr PoC-Pro-Windows.zip PoC-Pro-Windows
echo "Kit prêt : android/build/PoC-Pro-Windows.zip"
