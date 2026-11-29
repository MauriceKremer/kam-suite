#!/usr/bin/env bash
# Tag one kam-suite release. The release workflow then builds all three
# binaries from that tag and publishes one GitHub release.
#
#   ./scripts/release.sh            # asks for the version
#   ./scripts/release.sh 0.9.0      # or pass it
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

usage() {
	echo "usage: $0 [--help] [version]"
	echo
	echo "Checks that main is clean, creates the vX.Y.Z tag and pushes it."
	echo "The tag builds kam, kammon and kamstack into one release."
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
	usage
	exit 0
fi

version="${1:-}"
if [[ -z "$version" ]]; then
	read -r -p "New version (for example 0.9.0): " version
fi
version="${version#v}"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$ ]]; then
	echo "invalid version: $version" >&2
	exit 1
fi
tag="v$version"

for tool in git gh; do
	if ! command -v "$tool" >/dev/null 2>&1; then
		echo "missing required command: $tool" >&2
		exit 1
	fi
done

branch="$(git branch --show-current)"
if [[ "$branch" != "main" ]]; then
	echo "release from main, not $branch" >&2
	exit 1
fi
if [[ -n "$(git status --porcelain)" ]]; then
	echo "working tree is not clean; commit or stash first" >&2
	git status --short
	exit 1
fi

git fetch --tags --quiet origin
git pull --ff-only --quiet origin main
if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
	echo "tag $tag already exists locally" >&2
	exit 1
fi
if git ls-remote --exit-code --tags origin "refs/tags/$tag" >/dev/null 2>&1; then
	echo "tag $tag already exists on origin" >&2
	exit 1
fi

echo "Release $tag will build kam, kammon and kamstack into one release."
read -r -p "Continue? [y/N] " answer
if [[ ! "$answer" =~ ^[yY] ]]; then
	echo "aborted"
	exit 1
fi

git tag -a "$tag" -m "kam-suite $tag"
git push origin "$tag"
echo "pushed $tag; the release workflow is building it"
