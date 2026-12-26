#!/bin/sh
# Собирает .deb для amd64 и arm64 и общий архив для остальных Linux в папку out.
set -e
cd "$(dirname "$0")"; umask 022
v=$(sed -n 's/.*version = "\([0-9.]*\)".*/\1/p' main.go); out="$PWD/out"; mkdir -p "$out"
ld="-s -w -X main.lithiumSHA=$LITHIUM_SHA"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$ld" -o linux/dofamin .
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$ld" -o linux/dofamin-arm64 .
cp site/logos/dopamine/app-icon.svg linux/icon.svg
for arch in amd64 arm64; do
d=$(mktemp -d); chmod 755 "$d"; bin=linux/dofamin; [ $arch = arm64 ] && bin=linux/dofamin-arm64
i="$d/usr/share/icons/hicolor"
install -Dm755 $bin "$d/usr/bin/dofamin"
install -Dm644 linux/dofamin.desktop "$d/usr/share/applications/dofamin.desktop"
install -Dm644 site/logos/dopamine/app-icon.svg "$i/scalable/apps/dofamin.svg"
for s in 48 64 128 256 512; do mkdir -p "$i/${s}x$s/apps"; rsvg-convert -w $s -h $s site/logos/dopamine/app-icon.svg -o "$i/${s}x$s/apps/dofamin.png"; done
doc="$d/usr/share/doc/dofamin"; mkdir -p "$doc" "$d/DEBIAN"
{ echo "Дофамин использует открытые библиотеки. Их лицензии:"
  for m in github.com/godbus/dbus/v5 github.com/jezek/xgb golang.org/x/sys; do printf '\n== %s ==\n\n' "$m"; cat "$(go list -m -f '{{.Dir}}' $m)/LICENSE"; done
  printf '\n== Source Serif 4 ==\n\n'; cat site/fonts/LICENSE.txt
  printf '\n== Go ==\n\n'; cat "$(go env GOROOT)/LICENSE"; } > "$doc/copyright"
cat > "$d/DEBIAN/control" <<END
Package: dofamin
Version: $v
Architecture: $arch
Maintainer: Heliotropic <dofamin@localhost>
Installed-Size: $(du -sk --exclude=DEBIAN "$d" | cut -f1)
Depends: libc6, libstdc++6, libgomp1, libssl3t64 | libssl3
Recommends: libvulkan1, chromium | google-chrome-stable | microsoft-edge-stable | brave-browser | chromium-browser, xdg-utils
Section: utils
Priority: optional
Description: ИИ-помощник, который работает на твоём компьютере
 Чат, помощь с кодом и управление компьютером в отдельном окне.
 При первом запуске скачивает модель, около 3 ГБ. Дальше интернет не нужен.
END
(cd "$d" && find usr -type f -exec md5sum {} + > DEBIAN/md5sums)
dpkg-deb --root-owner-group -Zxz --build "$d" "$out/dofamin_${v}_$arch.deb"
rm -rf "$d"
done
tar -czf "$out/Dofamin-linux-$v.tar.gz" --owner=0 --group=0 --transform 's,^linux,Dofamin,' --exclude=dofamin.desktop linux
ls -la "$out"
