#!/usr/bin/env bash
# Gradi bin/racunbox-potpis u kontejneru, bez instaliranja paketa na sistem.
# Upotreba: ./build.sh          testovi i build
#           ./build.sh windows  bin/RacunBox-Potpis.exe (Windows 10/11, 64-bit)
#           ./build.sh paketi   dist/*.rpm i dist/*.deb
#           ./build.sh KOMANDA  proizvoljna komanda u istom okruženju
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

podman image exists racunbox-build:u24 || podman build -t racunbox-build:u24 -f Containerfile .
mkdir -p .cache/{mod,build} bin

run() {
  podman run --rm --security-opt label=disable -v "$PWD":/src -w /src \
    -e GOFLAGS=-modcacherw -e GOMODCACHE=/src/.cache/mod -e GOCACHE=/src/.cache/build \
    racunbox-build:u24 "$@"
}

if [[ "${1:-}" == windows ]]; then
  run env CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
    go build -trimpath -tags production -ldflags "-s -w -H windowsgui" -o bin/RacunBox-Potpis.exe .
  echo "Gotovo: $PWD/bin/RacunBox-Potpis.exe"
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
