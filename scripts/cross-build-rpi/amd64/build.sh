#!/usr/bin/env bash
# Builds lomod+lomoc for amd64 inside the buster build image
# (see Dockerfile.buster-build). The container is linux/amd64 even when the
# host is the arm64 Mac VM. Requires the image to already be built:
#   docker build --platform linux/amd64 -t lomod-amd64-buster-build -f Dockerfile.buster-build .
set -ex

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
mkdir -p "$REPO/scripts/cross-build-rpi/amd64/out"

# Without this, the binary panics on startup with `could not locate box
# "../cmd/lomod/static"`. Generated on the host (not inside the container)
# since the repo is bind-mounted -- the container sees it either way.
# Matches what `make build-lomod` does via its build-rice target. Reuses
# the same Go toolchain location build.sh (arm64/armhf) sets up.
# shellcheck source=../host-toolchain.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/host-toolchain.sh"
ensure_rice
( cd "$REPO/handler" && "$GO_TOOLCHAIN/bin/rice" embed-go )

docker run --rm --platform linux/amd64 \
  -v "$REPO:/src" -w /src \
  -e CGO_ENABLED=1 \
  -e GOOS=linux \
  -e GOARCH=amd64 \
  -e CGO_CFLAGS_ALLOW=-Xpreprocessor \
  -e GOCACHE=/tmp/gocache \
  -e GOPATH=/tmp/gopath \
  lomod-amd64-buster-build \
  bash -c '
    set -ex
    go build -mod=vendor -buildvcs=false -tags "sqlite_trace trace netgo" -ldflags "-s -w" -o /src/scripts/cross-build-rpi/amd64/out/lomod-amd64 ./cmd/lomod
    go build -mod=vendor -buildvcs=false -tags "sqlite_trace trace netgo" -ldflags "-s -w" -o /src/scripts/cross-build-rpi/amd64/out/lomoc-amd64 ./cmd/lomoc
  '

file "$REPO/scripts/cross-build-rpi/amd64/out/lomod-amd64" "$REPO/scripts/cross-build-rpi/amd64/out/lomoc-amd64"
echo "max GLIBC required:"
objdump -T "$REPO/scripts/cross-build-rpi/amd64/out/lomod-amd64" 2>/dev/null | grep -oE 'GLIBC_[0-9.]+' | sort -Vu | tail -1
