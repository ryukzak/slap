#!/bin/sh
# Releases slap from a clean, pushed master whose CI is green: asks, then tags
# and pushes. Saying no changes nothing. The tag starts CI, which publishes
# ryukzak/slap:<version> and drafts a GitHub release.
#
# Usage: script/release.sh <major|minor|patch|X.Y.Z>
set -eu

cd "$(dirname "$0")/.."

die() {
    echo "$*" >&2
    exit 1
}

[ $# -eq 1 ] || die "Usage: script/release.sh <major|minor|patch|X.Y.Z>"

git fetch -q --tags origin

# The latest X.Y.Z tag is the version; the build reads it via git describe.
current=$(git tag --list '[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | head -n 1)
current=${current:-0.0.0}
IFS=. read -r major minor patch <<EOF
$current
EOF

case $1 in
major) version="$((major + 1)).0.0" ;;
minor) version="$major.$((minor + 1)).0" ;;
patch) version="$major.$minor.$((patch + 1))" ;;
*)
    echo "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' ||
        die "Not a version or major, minor, patch: $1"
    version=$1
    ;;
esac

[ "$(git branch --show-current)" = master ] || die "Release from master."
[ -z "$(git status --porcelain --untracked-files=no)" ] || die "Commit or stash your changes first."
[ "$(git rev-parse HEAD)" = "$(git rev-parse origin/master)" ] ||
    die "master and origin/master differ; pull or push first."
git rev-parse -q --verify "refs/tags/$version" >/dev/null && die "$version exists."
git ls-remote --exit-code --tags origin "$version" >/dev/null && die "$version exists on origin."

head=$(git rev-parse HEAD)
ci=$(gh run list --workflow ci.yml --branch master --commit "$head" \
    --json status,conclusion --jq '.[0] | "\(.status)/\(.conclusion)"')
[ "$ci" = completed/success ] || die "CI for $head is not green (${ci:-no run}); wait for it or fix master."

printf "Release %s -> %s at %s: tag and push, starting the release? [y/N] " \
    "$current" "$version" "$(git log -1 --format='%h %s')"
read -r answer
case $answer in
y | Y) ;;
*) die "Nothing changed." ;;
esac

git tag -a "$version" -m "Release $version"
git push -q origin "$version"
echo "Pushed $version. Follow it with: gh run watch"
echo "Then edit and publish the draft: https://github.com/ryukzak/slap/releases"
