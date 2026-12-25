#!/bin/sh
# Run in the Linux source volume before using the application toolchain.
set -eu
fail() { printf 'toolchain mismatch in %s: expected %s, got %s\n' "$1" "$2" "$3" >&2; exit 1; }
expect() { [ "$2" = "$3" ] || fail "$@"; }
pinned() {
	printf '%s\n' "$2" | grep -Eq "^$3@sha256:[a-f0-9]{64}$" || fail "$1" "$3@sha256:<64 hex>" "$2"
}
from() { awk -v n="$2" 'toupper($1)=="FROM" && ++i==n {sub(/\r$/, "", $2); print $2}' "$1"; }
check() {
	pinned scripts/docker-check.sh "$GO_IMAGE" 'golang:[0-9]+[.][0-9]+[.][0-9]+-alpine'
	pinned scripts/docker-check.sh "$BUN_IMAGE" 'oven/bun:[0-9]+[.][0-9]+[.][0-9]+'
	pinned Dockerfile "$DEBIAN_IMAGE" 'debian:bookworm-slim'
	expect Dockerfile "$GO_IMAGE" "$(from Dockerfile 2)"
	expect Dockerfile "$BUN_IMAGE" "$(from Dockerfile 1)"
	expect Dockerfile "$DEBIAN_IMAGE" "$(from Dockerfile 3)"
	expect Dockerfile.dev "$GO_IMAGE" "$(from Dockerfile.dev 1)"
	expect Dockerfile.dev "$DEBIAN_IMAGE" "$(from Dockerfile.dev 2)"
	expect Dockerfile.systemone "$GO_IMAGE" "$(from Dockerfile.systemone 1)"
	go_version=${GO_IMAGE#golang:}
	go_version=${go_version%%-*}
	expect go.mod "$go_version" "$(awk '$1=="go" {sub(/\r$/, "", $2); print $2}' go.mod)"
	expect go.mod "go$go_version" "$(awk '$2=="+heroku" && $3=="goVersion" {sub(/\r$/, "", $4); print $4}' go.mod)"
	bun_version=${BUN_IMAGE#oven/bun:}
	expect web/package.json "bun@${bun_version%%@*}" "$(awk -F'"' '$2=="packageManager" {print $4}' web/package.json)"
	for file in Dockerfile Dockerfile.dev Dockerfile.systemone; do
		grep -Eq '^ENV .*GOTOOLCHAIN=local([[:space:]]|$)' "$file" || fail "$file" GOTOOLCHAIN=local missing
	done
}

check
if [ "${1:-}" = --test ]; then
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	mkdir "$tmp/web"
	cp Dockerfile* go.mod "$tmp"
	cp web/package.json "$tmp/web/"
	for file in Dockerfile Dockerfile.dev Dockerfile.systemone go.mod web/package.json; do
		sed -e 's/sha256:/sha256:0/' -e 's/^go .*/go 1.1.1/' -e 's/bun@/bun@0/' "$file" > "$tmp/$file"
		if (cd "$tmp"; check) 2>"$tmp/error"; then
			echo "missed drift in $file" >&2; exit 1
		fi
		grep -F "mismatch in $file:" "$tmp/error" >/dev/null
		cp "$file" "$tmp/$file"
	done
	echo 'toolchain: 5 negative fixtures passed'
fi
