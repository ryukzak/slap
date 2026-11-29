#!/usr/bin/env bash
# Tag a release. CI then publishes ryukzak/slap:<version> and drafts a GitHub release.
set -euo pipefail

if [ "$#" -ne 1 ]; then
    CURRENT_VERSION=$(git describe --tags --abbrev=0 2>/dev/null || echo "none")
    echo "Usage: $0 <new-version>" >&2
    echo "Example: $0 0.1.0" >&2
    echo "Current version: $CURRENT_VERSION" >&2
    exit 1
fi

NEW_VERSION="$1"

if ! [[ "$NEW_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "Error: Invalid version format '$NEW_VERSION'. Expected: X.Y.Z" >&2
    exit 1
fi

if [ "$(git symbolic-ref --short HEAD)" != "master" ]; then
    echo "Error: You must be on the master branch to release." >&2
    exit 1
fi

if ! git diff-index --quiet HEAD --; then
    echo "Error: You have uncommitted changes. Please commit or stash them before releasing." >&2
    exit 1
fi

git fetch --tags origin

if [ "$(git rev-list --count --left-only HEAD...@{u})" -gt 0 ]; then
    echo "Error: You have unpushed commits. Please push them before releasing." >&2
    exit 1
fi

if [ "$(git rev-list --count --left-only @{u}...HEAD)" -gt 0 ]; then
    echo "Error: You have unpulled commits. Please pull them before releasing." >&2
    exit 1
fi

if git rev-parse -q --verify "refs/tags/$NEW_VERSION" >/dev/null; then
    echo "Error: Git tag already exists: $NEW_VERSION" >&2
    exit 1
fi

HEAD_SHA=$(git rev-parse HEAD)
CI_STATUS=$(gh run list --workflow ci.yml --branch master --commit "$HEAD_SHA" \
    --json status,conclusion --jq '.[0] | "\(.status)/\(.conclusion)"')
if [ "$CI_STATUS" != "completed/success" ]; then
    echo "Error: CI for $HEAD_SHA is not green (${CI_STATUS:-no run}). Wait for it or fix master." >&2
    exit 1
fi

echo "Releasing $NEW_VERSION at $(git log -1 --format='%h %s')"
git tag -a "$NEW_VERSION" -m "Release $NEW_VERSION"
git push origin "$NEW_VERSION"

echo "Release $NEW_VERSION tagged. CI builds the image and drafts the release:"
echo "  https://github.com/ryukzak/slap/actions"
echo "  https://github.com/ryukzak/slap/releases"
