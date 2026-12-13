#!/bin/sh
# Builds the release archives of tomleditor into dist/.
#
#	scripts/release.sh VERSION
#
# VERSION is the tag of the release, embedded in the programs (tomleditor
# -version). It is one to four numbers separated by dots, optionally after
# a "v": a date like 2026.12.14 (2026.12.14.1 for another release on the
# same day), or a version like v1.2.3.
#
# Every program is built without cgo, so this runs on macOS only because of
# the tools making the application bundle (sips, iconutil, codesign, ditto).
set -eu

version=${1:?usage: scripts/release.sh VERSION}
if ! printf '%s\n' "$version" | grep -Eq '^v?[0-9]+(\.[0-9]+){0,3}$'; then
	echo "version must be numbers separated by dots, like 2026.12.14 or v1.2.3: $version" >&2
	exit 2
fi
if [ "$(uname)" != Darwin ]; then
	echo "making the macOS application bundle needs macOS" >&2
	exit 2
fi

# macOS takes at most three numbers for both versions, and CFBundleVersion
# must grow from one release to the next. A date (the first number is a
# year) becomes YEAR.MMDD.N, so that 2026.12.14 < 2026.12.14.1 <
# 2026.12.15 gives 2026.1214.0 < 2026.1214.1 < 2026.1215.0. Other versions
# are used as they are, with at most three numbers.
numbers=${version#v}
short=$(printf '%s' "$numbers" | cut -d. -f1-3)
bundle=$(printf '%s' "$numbers" | awk -F. '
	$1 >= 1000 && NF >= 3 { printf "%d.%d.%d", $1, $2 * 100 + $3, (NF > 3 ? $4 : 0); next }
	NF <= 3 { printf "%s", $0; next }
	{ exit 1 }') || {
	echo "a version of four numbers must be a date: $version" >&2
	exit 2
}

cd "$(dirname "$0")/.."
dist=dist
work=$dist/work
rm -rf "$dist"
mkdir -p "$work"

build() { # GOOS GOARCH OUTPUT PACKAGE [LDFLAGS]
	GOOS=$1 GOARCH=$2 CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X main.version=$version ${5:-}" -o "$3" "./cmd/$4"
}

# Windows and Linux: a folder with the programs and the license.
for target in windows/amd64 windows/arm64 linux/amd64 linux/arm64; do
	os=${target%/*}
	arch=${target#*/}
	name=tomleditor-$version-$os-$arch
	dir=$work/$name
	mkdir -p "$dir"
	exe=
	gui=
	if [ "$os" = windows ]; then
		exe=.exe
		gui=-H=windowsgui # no console window
	fi
	build "$os" "$arch" "$dir/tomleditor$exe" tomleditor "$gui"
	build "$os" "$arch" "$dir/tomleditor-core$exe" tomleditor-core
	cp LICENSE README.md assets/LICENSE-TOML-logo.txt "$dir/"
	if [ "$os" = windows ]; then
		(cd "$work" && zip -qr "../$name.zip" "$name")
	else
		tar -C "$work" -czf "$dist/$name.tar.gz" "$name"
	fi
done

# macOS: tomleditor.app for Apple silicon only, with tomleditor-core.
name=tomleditor-$version-macos-arm64
dir=$work/$name
app=$dir/tomleditor.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
build darwin arm64 "$app/Contents/MacOS/tomleditor" tomleditor
build darwin arm64 "$dir/tomleditor-core" tomleditor-core

iconset=$work/tomleditor.iconset
mkdir -p "$iconset"
for s in 16 32 128 256 512; do
	sips -z "$s" "$s" assets/icon.png --out "$iconset/icon_${s}x${s}.png" >/dev/null
	d=$((s * 2))
	sips -z "$d" "$d" assets/icon.png --out "$iconset/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns -o "$app/Contents/Resources/tomleditor.icns" "$iconset"

cat >"$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en</string>
	<key>CFBundleDisplayName</key>
	<string>tomleditor</string>
	<key>CFBundleExecutable</key>
	<string>tomleditor</string>
	<key>CFBundleIconFile</key>
	<string>tomleditor</string>
	<key>CFBundleIdentifier</key>
	<string>com.github.TomoCLINIC.tomleditor</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>tomleditor</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>$short</string>
	<key>CFBundleVersion</key>
	<string>$bundle</string>
	<key>LSApplicationCategoryType</key>
	<string>public.app-category.productivity</string>
	<key>LSArchitecturePriority</key>
	<array>
		<string>arm64</string>
	</array>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF
plutil -lint "$app/Contents/Info.plist" >/dev/null

# The icon of the app comes from the TOML logo: keep its license with it.
cp assets/LICENSE-TOML-logo.txt "$app/Contents/Resources/"

# Not notarized: sign ad hoc, so that the bundle is at least consistent.
codesign --force --deep --sign - "$app"
codesign --verify --deep --strict "$app"
cp LICENSE README.md assets/LICENSE-TOML-logo.txt "$dir/"
ditto -c -k --keepParent "$dir" "$dist/$name.zip"

rm -rf "$work"
(cd "$dist" && shasum -a 256 -- * >SHA256SUMS)
ls -l "$dist"
