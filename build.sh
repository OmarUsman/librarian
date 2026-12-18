#!/bin/sh
# Builds Librarian.app (universal: Apple silicon + Intel) and Librarian-windows.exe.
# Run on a Mac with Go and the Xcode command line tools.
#
#   ./build.sh            # into ./dist
#   ./build.sh <folder>   # into <folder>, e.g. /Volumes/Storage/Librarian
set -eu
cd "$(dirname "$0")"
OUT="${1:-dist}"
VERSION="${VERSION:-$(git describe --tags --always 2>/dev/null || echo dev)}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Building Mac app ($VERSION)…"
for arch in arm64 amd64; do
	CGO_ENABLED=1 GOOS=darwin GOARCH=$arch \
		go build -trimpath -ldflags="-s -w" -o "$TMP/Librarian-$arch" .
done

APP="$TMP/Librarian.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
lipo -create -output "$APP/Contents/MacOS/Librarian" "$TMP/Librarian-arm64" "$TMP/Librarian-amd64"
sed "s/VERSION/$VERSION/g" packaging/macos/Info.plist > "$APP/Contents/Info.plist"
cp packaging/macos/AppIcon.icns "$APP/Contents/Resources/AppIcon.icns"
xattr -cr "$APP"
codesign --force --deep --sign - "$APP"

echo "Building Windows app…"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
	go build -trimpath -ldflags="-s -w" -o "$TMP/Librarian-windows.exe" .

mkdir -p "$OUT"
rm -rf "$OUT/Librarian.app"
# ditto copies the bundle without creating ._ files on exFAT drives
ditto --norsrc --noextattr "$APP" "$OUT/Librarian.app"
cp "$TMP/Librarian-windows.exe" "$OUT/Librarian-windows.exe"
find "$OUT" -name '._*' -delete 2>/dev/null || true
echo "Done: $OUT/Librarian.app and $OUT/Librarian-windows.exe"
