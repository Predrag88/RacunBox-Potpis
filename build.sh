#!/usr/bin/env bash
# Gradi bin/racunbox-potpis u kontejneru, bez instaliranja paketa na sistem.
# Upotreba: ./build.sh          testovi i build
#           ./build.sh windows  dist/RacunBox-Potpis-Setup-*.exe (Windows 10/11, 64-bit)
#           ./build.sh paketi   dist/*.rpm i dist/*.deb
#           ./build.sh KOMANDA  proizvoljna komanda u istom okruženju
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

podman image exists racunbox-build:u24 || podman build -t racunbox-build:u24 -f Containerfile .
mkdir -p .cache/{mod,build} bin
image=racunbox-build:u24

run() {
  podman run --rm --security-opt label=disable -v "$PWD":/src -w /src \
    -e GOFLAGS=-modcacherw -e GOMODCACHE=/src/.cache/mod -e GOCACHE=/src/.cache/build \
    "$image" "$@"
}

if [[ "${1:-}" == windows ]]; then
  image=racunbox-build:win2
  podman image exists $image || podman build -t $image packaging/windows
  # Zvanični Microsoft-ov program koji po potrebi instalira WebView2.
  wv=.cache/MicrosoftEdgeWebview2Setup.exe
  [[ -s $wv ]] || curl -fL --retry 3 -o $wv "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
  mkdir -p dist
  run packaging/windows/resursi.sh
  run packaging/windows/kartica/napravi.sh
  run env CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
    go build -trimpath -tags production -ldflags "-s -w -H windowsgui" -o bin/RacunBox-Potpis.exe .
  run makensis -V2 -DVERSION="$(cat VERSION)" packaging/windows/drajver.nsi
  run makensis -V2 -DVERSION="$(cat VERSION)" packaging/windows/setup.nsi
  ls -l dist
  exit
fi
if (($#)) && [[ $1 != paketi ]]; then run "$@"; exit; fi

run sh -c 'go test ./... && go build -trimpath -tags production -ldflags "-s -w" -o bin/racunbox-potpis .'
echo "Gotovo: $PWD/bin/racunbox-potpis"

if [[ "${1:-}" == paketi ]]; then
  mkdir -p dist
  run env VERSION="$(cat VERSION)" sh -c 'for p in rpm deb; do
    go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.2 package -f packaging/nfpm.yaml -p $p -t "dist/RacunBox-Potpis-$VERSION.$p" || exit 1; done'
  ls -l dist
fi
