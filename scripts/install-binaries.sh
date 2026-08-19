#!/usr/bin/env bash
#
# Puts the pinned tailscale/tailscaled binaries into ./bin, which is where
# internal/binary's resolver looks first.
#
# The version is pinned and the result is verified: `tailscale status --json`
# changes shape between releases, and stp2p parses it with a hand-rolled DTO, so
# "whatever the machine happened to have" is not an acceptable input.
#
# We deliberately do not vendor or embed these (~50MB combined): the release
# artifact stays small, and upgrading is a version bump here.
#
# Sources, in order of preference:
#   1. $TAILSCALE_LOCAL_BIN_DIR — copy from a directory that already has them
#   2. Linux : the static tarball from pkgs.tailscale.com, checked against
#              scripts/tailscale-checksums.txt
#   3. others: built from the tailscale.com Go module at the pinned version,
#              where the module checksum database provides the integrity guarantee
#   4. macOS : Homebrew — opt-in only, because a formula cannot be pinned
#
# Environment:
#   TAILSCALE_VERSION        override the pinned version (also changes the checksum lookup)
#   BIN_DIR                  destination, default ./bin
#   TAILSCALE_LOCAL_BIN_DIR  copy from here instead of downloading
#   TAILSCALE_ALLOW_UNPINNED accept a version that is not the pinned one (1 to enable)

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

VERSION="${TAILSCALE_VERSION:-1.92.3}"
BIN_DIR="${BIN_DIR:-./bin}"
BASE_URL="${TAILSCALE_PKG_BASE_URL:-https://pkgs.tailscale.com/stable}"
CHECKSUMS="${TAILSCALE_CHECKSUMS:-./scripts/tailscale-checksums.txt}"
ALLOW_UNPINNED="${TAILSCALE_ALLOW_UNPINNED:-0}"
tmp=""

log() { printf '==> %s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

detect_os() {
  case "$(uname -s)" in
    Darwin) printf 'darwin' ;;
    Linux)  printf 'linux' ;;
    *)      die "unsupported OS $(uname -s); only darwin and linux are supported" ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    arm64|aarch64) printf 'arm64' ;;
    x86_64|amd64)  printf 'amd64' ;;
    *)             die "unsupported architecture $(uname -m)" ;;
  esac
}

sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    die "neither sha256sum nor shasum is available, so the download cannot be verified"
  fi
}

# Looks the expected digest up by filename. A missing entry is fatal rather than
# skipped: silently downgrading to "downloaded something" is exactly the failure
# this file exists to prevent.
expected_sha256() {
  local file="$1" want
  [[ -r "$CHECKSUMS" ]] || die "checksum file ${CHECKSUMS} is missing"
  want="$(awk -v f="$file" '$2 == f {print $1}' "$CHECKSUMS" | head -n1)"
  [[ -n "$want" ]] || die "no checksum for ${file} in ${CHECKSUMS}; add it before pinning version ${VERSION}"
  printf '%s' "$want"
}

verify_sha256() {
  local file="$1" name="$2" want got
  want="$(expected_sha256 "$name")"
  got="$(sha256_of "$file")"
  if [[ "$got" != "$want" ]]; then
    die "checksum mismatch for ${name}: got ${got}, expected ${want}"
  fi
  log "sha256 verified"
}

install_from_dir() {
  local src="$1"
  for name in tailscale tailscaled; do
    [[ -x "${src}/${name}" ]] || die "${src}/${name} is missing or not executable"
  done

  log "copying binaries from ${src}"
  mkdir -p "$BIN_DIR"
  install -m 0755 "${src}/tailscale" "${BIN_DIR}/tailscale"
  install -m 0755 "${src}/tailscaled" "${BIN_DIR}/tailscaled"
}

install_linux_tarball() {
  local arch tarball url
  arch="$(detect_arch)"
  tarball="tailscale_${VERSION}_${arch}.tgz"
  url="${BASE_URL}/${tarball}"

  command -v curl >/dev/null || die "curl is required"
  command -v tar >/dev/null || die "tar is required"

  # Deliberately not local: the EXIT trap runs after this function has returned,
  # where a local would be out of scope and unset -u would abort the cleanup.
  tmp="$(mktemp -d)"
  trap 'rm -rf "${tmp:-}"' EXIT

  log "downloading ${url}"
  curl -fsSL --retry 3 -o "${tmp}/${tarball}" "$url" \
    || die "download failed; check that version ${VERSION} exists at ${BASE_URL}"

  verify_sha256 "${tmp}/${tarball}" "$tarball"

  log "extracting"
  tar -xzf "${tmp}/${tarball}" -C "$tmp"
  install_from_dir "${tmp}/tailscale_${VERSION}_${arch}"
}

# Upstream publishes static tarballs for Linux only, and a Homebrew formula
# cannot be held at a version. Building the module at an exact tag is therefore
# the only way to get a pinned macOS binary; the Go checksum database verifies
# the source, so this needs no entry in tailscale-checksums.txt.
install_from_source() {
  local bin
  command -v go >/dev/null \
    || die "building the pinned version needs the Go toolchain; install Go, or set TAILSCALE_LOCAL_BIN_DIR, or TAILSCALE_ALLOW_UNPINNED=1 to use Homebrew"

  mkdir -p "$BIN_DIR"
  bin="$(cd "$BIN_DIR" && pwd)"   # go install rejects a relative GOBIN

  log "building tailscale ${VERSION} from source (a few minutes on a cold module cache)"
  for name in tailscale tailscaled; do
    GOBIN="$bin" go install "tailscale.com/cmd/${name}@v${VERSION}" \
      || die "go install tailscale.com/cmd/${name}@v${VERSION} failed"
  done
}

install_darwin_brew() {
  command -v brew >/dev/null || die "Homebrew is not installed"
  warn "Homebrew cannot pin a version; the result may not be ${VERSION}"

  log "installing tailscale via Homebrew"
  brew list tailscale >/dev/null 2>&1 || brew install tailscale
  install_from_dir "$(brew --prefix tailscale)/bin"
}

# The installed binary is the last word: a copied directory, a moved tag or a
# cached Homebrew bottle can all disagree with what was asked for.
report() {
  local got
  got="$("${BIN_DIR}/tailscale" version | head -n1)"

  if [[ "$got" != "$VERSION"* ]]; then
    if [[ "$ALLOW_UNPINNED" == "1" ]]; then
      warn "installed ${got}, which is not the pinned ${VERSION} (allowed by TAILSCALE_ALLOW_UNPINNED)"
    else
      die "installed ${got}, but ${VERSION} is pinned; set TAILSCALE_ALLOW_UNPINNED=1 to accept it"
    fi
  fi

  log "installed tailscale ${got} into ${BIN_DIR}"
}

main() {
  if [[ -n "${TAILSCALE_LOCAL_BIN_DIR:-}" ]]; then
    install_from_dir "$TAILSCALE_LOCAL_BIN_DIR"
  elif [[ "$(detect_os)" == "linux" ]]; then
    install_linux_tarball
  elif [[ "$ALLOW_UNPINNED" == "1" ]] && command -v brew >/dev/null 2>&1; then
    install_darwin_brew
  else
    install_from_source
  fi

  report
}

main "$@"
