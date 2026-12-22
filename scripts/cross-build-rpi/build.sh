#!/usr/bin/env bash
# Cross-builds lomod + lomoc for Raspberry Pi against the Debian buster
# sysroots extracted by 02-extract-sysroots.sh. Usage:
#   build.sh arm64    (aarch64, 64-bit Pi OS)
#   build.sh armhf    (armv7, 32-bit Pi OS)
set -ex

TARGET="$1"
case "$TARGET" in
  arm64)
    SYSROOT="$HOME/sysroots/aarch64"
    CC=aarch64-linux-gnu-gcc
    GOARCH=arm64
    GOARM=
    LIBDIR=aarch64-linux-gnu
    EXTRA_CFLAGS=
    ;;
  armhf)
    SYSROOT="$HOME/sysroots/armhf"
    CC=arm-linux-gnueabihf-gcc
    GOARCH=arm
    GOARM=7
    LIBDIR=arm-linux-gnueabihf
    # Ubuntu 24.04's 32-bit ARM cross-gcc defaults to the 64-bit time_t ABI,
    # which buster's glibc doesn't have. Force the classic 32-bit API.
    EXTRA_CFLAGS=-D_TIME_BITS=32
    ;;
  *)
    echo "usage: $0 {arm64|armhf}" >&2
    exit 1
    ;;
esac

# shellcheck source=host-toolchain.sh
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/host-toolchain.sh"
ensure_host_go

export CC
export CGO_ENABLED=1
export GOOS=linux
export GOARCH
export GOARM
export CGO_CFLAGS_ALLOW=-Xpreprocessor
# -B: gcc's own multiarch directory is searched before --sysroot. On the arm64
# Mac VM that directory is the host glibc (GLIBC_2.34+), so the binary would
# not run on Debian buster. -B makes the sysroot's crt and libc win. On amd64
# WSL the cross compiler already prefers the sysroot; the same -B is a no-op
# there as long as those directories exist, which they do after 02-extract-sysroots.sh.
SYSROOT_B="-B$SYSROOT/usr/lib/$LIBDIR -B$SYSROOT/lib/$LIBDIR"
export CGO_CFLAGS="--sysroot=$SYSROOT $SYSROOT_B $EXTRA_CFLAGS"
# -static-libgcc: avoid pulling in the host cross-toolchain's own libgcc_s.so.1
# (built for a much newer glibc than buster's). See README.md.
export CGO_LDFLAGS="--sysroot=$SYSROOT $SYSROOT_B -static-libgcc"
export PKG_CONFIG_LIBDIR="$SYSROOT/usr/lib/$LIBDIR/pkgconfig:$SYSROOT/usr/local/lib/pkgconfig:$SYSROOT/usr/share/pkgconfig"
export PKG_CONFIG_SYSROOT_DIR="$SYSROOT"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO"

pkg-config --cflags --libs vips sqlite3 >/dev/null

# Without this, the binary panics on startup with `could not locate box
# "../cmd/lomod/static"` -- rice.MustFindBox() needs either this generated
# file (embedding the static UI assets into the binary) or the actual
# static/ directory to exist next to the running binary, which it won't in
# a packaged install. Matches what `make build-lomod` does via its
# build-rice target.
# rice must be a native binary. ensure_rice installs one for this host
# (amd64 WSL, or arm64 in the Mac VM) and ignores a Darwin rice in ~/go/bin.
ensure_rice
( cd handler && "$GO_TOOLCHAIN/bin/rice" embed-go )

# netgo: this sysroot's libresolv only exports __res_search, not the plain
# res_search alias Go's cgo resolver expects. netgo uses the pure-Go
# resolver instead, sidestepping that symbol. CGO stays on for sqlite3/vips.
BUILD_TAGS='sqlite_trace trace netgo'

go build -mod=vendor -tags "$BUILD_TAGS" -ldflags "-s -w" -o "/tmp/lomod-$TARGET" ./cmd/lomod
go build -mod=vendor -tags "$BUILD_TAGS" -ldflags "-s -w" -o "/tmp/lomoc-$TARGET" ./cmd/lomoc

file "/tmp/lomod-$TARGET" "/tmp/lomoc-$TARGET"
# Buster is glibc 2.28. On an arm64 host the aarch64 cross-gcc can see the
# host's own libraries (same architecture); a newer GLIBC_* means it did.
max_glibc="$(objdump -T "/tmp/lomod-$TARGET" 2>/dev/null | grep -oE 'GLIBC_[0-9.]+' | sort -Vu | tail -1 || true)"
echo "max GLIBC required: ${max_glibc:-unknown}"
if [ -n "$max_glibc" ]; then
  glibc_ver="${max_glibc#GLIBC_}"
  higher="$(printf '%s\n%s\n' 2.28 "$glibc_ver" | sort -V | tail -1)"
  [ "$higher" = 2.28 ] || {
    echo "GLIBC $max_glibc is newer than Debian buster (2.28); the link picked up host libraries" >&2
    exit 1
  }
elif [ "$TARGET" = arm64 ]; then
  echo "could not read GLIBC versions from /tmp/lomod-$TARGET" >&2
  exit 1
fi
