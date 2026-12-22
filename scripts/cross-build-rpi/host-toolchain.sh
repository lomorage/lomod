#!/usr/bin/env bash
# Go toolchain that runs on this Linux host, used only to execute `rice`.
# WSL is amd64. The Mac build VM is arm64. The lomod binaries are still
# built for their target arch (cross-gcc, or an amd64 container).
GO_VERSION="${GO_VERSION:-1.26.5}"
GO_TOOLCHAIN="${GO_TOOLCHAIN:-$HOME/go-toolchain}"

host_goarch() {
  case "$(uname -m)" in
    x86_64|amd64) echo amd64 ;;
    aarch64|arm64) echo arm64 ;;
    *) echo "unsupported Linux host arch: $(uname -m)" >&2; return 1 ;;
  esac
}

ensure_host_go() {
  local arch tmp
  arch="$(host_goarch)"
  if [ -x "$GO_TOOLCHAIN/bin/go" ] && ! "$GO_TOOLCHAIN/bin/go" version >/dev/null 2>&1; then
    echo "removing $GO_TOOLCHAIN (go does not run on $(uname -m))" >&2
    rm -rf "$GO_TOOLCHAIN"
  fi
  if [ ! -x "$GO_TOOLCHAIN/bin/go" ]; then
    tmp=$(mktemp -d)
    curl -fsSL -o "$tmp/go.tar.gz" "https://go.dev/dl/go${GO_VERSION}.linux-${arch}.tar.gz"
    mkdir -p "$GO_TOOLCHAIN"
    tar -C "$GO_TOOLCHAIN" --strip-components=1 -xzf "$tmp/go.tar.gz"
    rm -rf "$tmp"
  fi
  export PATH="$GO_TOOLCHAIN/bin:$PATH"
}

# Install rice for this host. A Darwin rice left in ~/go/bin by the Mac
# itself must not be picked up: the home directory is mounted into the VM.
# Call "$GO_TOOLCHAIN/bin/rice", not `rice` on PATH.
ensure_rice() {
  local arch rc
  ensure_host_go
  arch="$(host_goarch)"
  rc=0
  if [ -x "$GO_TOOLCHAIN/bin/rice" ]; then
    # A binary for the wrong architecture exits 126. rice itself exits 0 or 2
    # for --help, which still means it ran.
    "$GO_TOOLCHAIN/bin/rice" --help >/dev/null 2>&1 || rc=$?
  else
    rc=127
  fi
  if [ "$rc" -ge 126 ]; then
    rm -f "$GO_TOOLCHAIN/bin/rice"
    env -u GOARCH -u GOARM -u GOOS -u CC -u CGO_ENABLED -u CGO_CFLAGS -u CGO_LDFLAGS \
      -u CGO_CFLAGS_ALLOW -u PKG_CONFIG_LIBDIR -u PKG_CONFIG_SYSROOT_DIR \
      GOOS=linux GOARCH="$arch" CGO_ENABLED=0 GOBIN="$GO_TOOLCHAIN/bin" \
      "$GO_TOOLCHAIN/bin/go" install github.com/GeertJohan/go.rice/rice@v1.0.2
  fi
}
