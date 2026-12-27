#!/bin/sh
set -eu

version=${USEMINE_VERSION:-}
if ! printf '%s\n' "$version" | awk '
    NR != 1 || !/^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/ {exit 1}
'; then
    echo 'Expected a version like 0.1.0.' >&2
    exit 1
fi
if [ "${1:-}" = "--validate" ]; then
    exit 0
fi
tag="v$version"
head=$(git rev-parse HEAD)
changes=$(git status --porcelain)
if [ -n "$changes" ]; then
    echo 'Commit or set aside local changes before releasing.' >&2
    exit 1
fi
refs=$(git ls-remote --refs origin refs/heads/main "refs/tags/$tag")
if [ "$(printf '%s\n' "$refs" | awk '$2=="refs/heads/main" {print $1}')" != "$head" ]; then
    echo 'HEAD must match main on origin. Check your branch and sync it first.' >&2
    exit 1
fi
if git show-ref --verify --quiet "refs/tags/$tag" || printf '%s\n' "$refs" | grep -Fq "refs/tags/$tag"; then
    echo "$tag already exists." >&2
    exit 1
fi

# Push only this commit as a new lightweight tag. Never move a published tag.
git push origin "$head:refs/tags/$tag"
git tag "$tag" "$head"
echo "Pushed $tag. Check GitHub Actions for release progress."
