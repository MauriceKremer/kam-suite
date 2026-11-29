#!/bin/sh
# prepare-release.sh stages the small files that travel inside the archives.
# GoReleaser runs it as a before hook; the archives pick the files up from
# .release/. The KAM config shipped to a Pi must not keep the maintainer's
# macOS serial port, so it is rewritten to /dev/ttyUSB0 (kamstack later
# replaces that with a by-id path).
set -eu

cd "$(dirname "$0")/.."

rm -rf .release
mkdir -p .release

sed -E 's#^([[:space:]]*port:[[:space:]]*).*$#\1"/dev/ttyUSB0"#' kam/kam.yml > .release/kam.yml
cp kammon/kammon.yml .release/kammon.yml
cp LICENSE .release/LICENSE
