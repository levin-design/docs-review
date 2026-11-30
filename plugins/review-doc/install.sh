#!/usr/bin/env bash
set -euo pipefail

REPO="https://github.com/levin-design/docs-review"
MARKETPLACE="levin-design-docs-review"
VERSION="${REVIEW_DOC_VERSION:-latest}"
INSTALL_DIR="${REVIEW_DOC_INSTALL_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/docs-review}"
BIN_DIR="${REVIEW_DOC_BIN_DIR:-$HOME/.local/bin}"

fail() {
  printf 'review-doc install: %s\n' "$*" >&2
  exit 1
}

command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  MINGW*|MSYS*|CYGWIN*) os=windows ;;
  *) fail "unsupported operating system: $(uname -s)" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported architecture: $(uname -m)" ;;
esac

ext=""
if [ "$os" = windows ]; then
  ext=.exe
fi

if [ "$VERSION" = latest ]; then
  release_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$REPO/releases/latest")
  tag=${release_url##*/}
else
  tag=$VERSION
  case "$tag" in
    v*) ;;
    *) tag=v$tag ;;
  esac
fi
case "$tag" in
  v[0-9]*) ;;
  *) fail "could not determine a release tag; set REVIEW_DOC_VERSION, for example to 1.3.0" ;;
esac

asset="reviewdoc-$os-$arch$ext"
work=$(mktemp -d "${TMPDIR:-/tmp}/review-doc-install.XXXXXX")
trap 'rm -rf "$work"' EXIT HUP INT TERM

printf 'Downloading review-doc %s (%s/%s)...\n' "$tag" "$os" "$arch"
curl -fsSL "$REPO/archive/refs/tags/$tag.tar.gz" -o "$work/source.tar.gz"
mkdir "$work/repo"
tar -xzf "$work/source.tar.gz" -C "$work/repo" --strip-components=1

plugin="$work/repo/plugins/review-doc"
[ -f "$plugin/.claude-plugin/plugin.json" ] || fail "the release source archive is incomplete"
mkdir -p "$plugin/bin"
curl -fsSL "$REPO/releases/download/$tag/$asset" -o "$plugin/bin/reviewdoc$ext"
chmod +x "$plugin/bin/reviewdoc$ext"
"$plugin/bin/reviewdoc$ext" settings show >/dev/null

INSTALL_DIR=${INSTALL_DIR%/}
case "$INSTALL_DIR" in
  ""|/|"$HOME") fail "refusing to replace unsafe install directory: $INSTALL_DIR" ;;
esac
mkdir -p "$(dirname "$INSTALL_DIR")"
if [ -e "$INSTALL_DIR" ] || [ -L "$INSTALL_DIR" ]; then
  rm -rf "$INSTALL_DIR"
fi
mv "$work/repo" "$INSTALL_DIR"

binary="$INSTALL_DIR/plugins/review-doc/bin/reviewdoc$ext"
mkdir -p "$BIN_DIR"
if [ "$os" = windows ]; then
  # A shell launcher keeps the real executable beside the plugin resources.
  printf '#!/bin/sh\nexec "%s" "$@"\n' "$binary" > "$BIN_DIR/reviewdoc"
  chmod +x "$BIN_DIR/reviewdoc"
else
  ln -sfn "$binary" "$BIN_DIR/reviewdoc"
fi

printf '\nInstalled review-doc %s to %s\n' "$tag" "$INSTALL_DIR"
printf 'In Claude Code, run these commands:\n\n'
printf '  /plugin marketplace add %s\n' "$INSTALL_DIR"
printf '  /plugin install review-doc@%s\n' "$MARKETPLACE"
printf '  /reload-plugins\n'
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) printf '\nAdd %s to PATH to use the reviewdoc command in new terminals.\n' "$BIN_DIR" ;;
esac
