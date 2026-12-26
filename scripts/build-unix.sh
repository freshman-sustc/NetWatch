#!/usr/bin/env bash
# Run on the target desktop OS. The macOS toolchain produces a universal app.
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=1
platform=$(go env GOOS)
cpu=$(go env GOHOSTARCH)
case "$cpu" in
  amd64) label=x64 ;;
  arm64) label=arm64 ;;
  *) echo "Unsupported architecture $cpu" >&2; exit 1 ;;
esac
export GOARCH=$cpu
tags=desktop,production
case "$platform" in
  darwin) export MACOSX_DEPLOYMENT_TARGET=13.0 ;;
  linux) tags=$tags,webkit2_41 ;;
  *) echo "Use macOS or Linux" >&2; exit 1 ;;
esac

go mod download
go mod verify
(cd ui && npm ci --no-fund --no-audit && npm run build)
go vet -tags "$tags" ./...
go test -tags "$tags" -count=1 ./...
mkdir -p build/release
version=$(node -p 'require("./ui/package.json").version')
release=build/release/NetWatch-v$version
work=$(mktemp -d "$PWD/build/stage.XXXXXXXX")
node scripts/notices.mjs "$tags" "$work/THIRD-PARTY-NOTICES.txt"
cp docs/QuickStart.txt "$work/"
compile() {
  GOARCH=$1 go build -tags "$tags" -trimpath -ldflags='-s -w' -o "$2" .
}

if [[ "$platform" == darwin ]]; then
  app=$work/NetWatch.app
  res=$app/Contents/Resources
  binary=$app/Contents/MacOS/NetWatch
  icons=$work/NetWatch.iconset
  mkdir -p "$app/Contents/MacOS" "$res" "$icons"
  sed "s/__VERSION__/$version/g" packaging/Info.plist >"$app/Contents/Info.plist"
  plutil -lint "$app/Contents/Info.plist"
  cp "$work/"*.txt "$res/"
  for size in 16 32 128 256 512; do
    sips -z "$size" "$size" assets/netwatch-1024.png --out "$icons/icon_${size}x${size}.png" >/dev/null
    sips -z "$((2*size))" "$((2*size))" assets/netwatch-1024.png --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
  done
  iconutil -c icns "$icons" -o "$res/NetWatch.icns"
  compile arm64 "$work/apple"
  compile amd64 "$work/intel"
  lipo -create "$work/apple" "$work/intel" -output "$binary"
  lipo "$binary" -verify_arch x86_64 arm64
  codesign --force --sign - --timestamp=none "$app"
  codesign --verify --deep --strict --verbose=2 "$app"
  "$binary" --self-test
  if [[ "${1:-}" == --check-ui ]]; then "$binary" --check-ui; fi
  ditto -c -k --keepParent "$app" "$release-macos-universal.zip"
else
  binary=$work/netwatch
  compile "$cpu" "$binary"
  "$binary" --self-test
  if [[ "${1:-}" == --check-ui ]]; then
    xvfb-run -a -s '-screen 0 1440x960x24' dbus-run-session -- "$binary" --check-ui
  fi
  tar -C "$work" -czf "$release-linux-$label.tar.gz" netwatch QuickStart.txt THIRD-PARTY-NOTICES.txt

  root=$work/deb
  mkdir -p "$root/DEBIAN"
  install -Dm755 "$binary" "$root/usr/bin/netwatch"
  install -Dm644 packaging/netwatch.desktop "$root/usr/share/applications/netwatch.desktop"
  install -Dm644 assets/netwatch.png "$root/usr/share/icons/hicolor/256x256/apps/netwatch.png"
  install -Dm644 "$work/QuickStart.txt" "$root/usr/share/doc/netwatch/QuickStart.txt"
  install -Dm644 "$work/THIRD-PARTY-NOTICES.txt" "$root/usr/share/doc/netwatch/copyright"
  desktop-file-validate "$root/usr/share/applications/netwatch.desktop"
  # Let the build host derive the minimum GLib, GTK and WebKit library versions.
  mkdir -p "$work/debian"
  cat >"$work/debian/control" <<EOF
Source: netwatch
Section: net
Priority: optional
Maintainer: NetWatch <freshman-sustc@users.noreply.github.com>

Package: netwatch
Architecture: any
Description: Local network quality recorder
EOF
  requires=$(cd "$work" && dpkg-shlibdeps -O -e./deb/usr/bin/netwatch)
  [[ "$requires" == shlibs:Depends=* ]]
  cat >"$root/DEBIAN/control" <<EOF
Package: netwatch
Version: $version
Architecture: $cpu
Section: net
Priority: optional
Maintainer: NetWatch <freshman-sustc@users.noreply.github.com>
Depends: ${requires#shlibs:Depends=}, iproute2, iputils-ping
Recommends: fonts-noto-cjk
Installed-Size: $(du -sk "$root/usr" | cut -f1)
Homepage: https://github.com/freshman-sustc/NetWatch
Description: Local network quality recorder
 Monitor gateway and internet latency, packet loss, outages and DNS timings.
EOF
  package=$release-linux-$label.deb
  dpkg-deb --build --root-owner-group "$root" "$package"
  dpkg-deb --info "$package"
  dpkg-deb --contents "$package"
  dpkg-deb -x "$package" "$work/extracted"
  cmp "$binary" "$work/extracted/usr/bin/netwatch"
fi
