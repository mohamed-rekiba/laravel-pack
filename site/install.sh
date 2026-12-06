#!/bin/sh
# Installs the laravel-pack CLI on Linux or macOS:
#
#   curl -fsSL https://mohamed-rekiba.github.io/laravel-pack/install.sh | sh
#
# It downloads the binary of the latest release, checks it against the
# SHA256SUMS of that release, and installs it to ~/.local/bin.
#
# Settings:
#   LARAVEL_PACK_VERSION      a release to install, such as v0.3.0
#   LARAVEL_PACK_INSTALL_DIR  the folder to install to
#   LARAVEL_PACK_BASE_URL     the folder that holds the release files, for tests
set -eu

repo="mohamed-rekiba/laravel-pack"

fail() {
	echo "laravel-pack install: $*" >&2
	exit 1
}

case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=macos ;;
*) fail "this script installs on Linux and macOS. On Windows, run install.ps1." ;;
esac

case "$(uname -m)" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "$(uname -m) is not amd64 or arm64." ;;
esac

version="${LARAVEL_PACK_VERSION:-latest}"
if [ -n "${LARAVEL_PACK_BASE_URL:-}" ]; then
	base="$LARAVEL_PACK_BASE_URL"
elif [ "$version" = latest ]; then
	base="https://github.com/$repo/releases/latest/download"
else
	base="https://github.com/$repo/releases/download/$version"
fi
file="laravel-pack-$os-$arch"
dir="${LARAVEL_PACK_INSTALL_DIR:-$HOME/.local/bin}"

download() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$1" -o "$2"
	elif command -v wget >/dev/null 2>&1; then
		wget -q "$1" -O "$2"
	else
		fail "install curl or wget."
	fi
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d' ' -f1
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		fail "install sha256sum or shasum, to check the download."
	fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $file ($version)"
download "$base/$file" "$tmp/$file" || fail "could not download $base/$file"
download "$base/SHA256SUMS" "$tmp/SHA256SUMS" || fail "could not download $base/SHA256SUMS"

want="$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")"
[ -n "$want" ] || fail "SHA256SUMS has no line for $file."
[ "$(sha256 "$tmp/$file")" = "$want" ] || fail "$file does not match SHA256SUMS. Nothing was installed."

mkdir -p "$dir"
chmod 755 "$tmp/$file"
mv "$tmp/$file" "$dir/laravel-pack"
echo "Installed $("$dir/laravel-pack" version) to $dir/laravel-pack"

case ":$PATH:" in
*":$dir:"*) ;;
*) echo "Add $dir to your PATH, then run laravel-pack. For example, in ~/.profile: export PATH=\"$dir:\$PATH\"" ;;
esac
