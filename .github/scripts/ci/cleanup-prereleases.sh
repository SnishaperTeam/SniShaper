#!/usr/bin/env bash
# Recycle obsolete prereleases. Two rules, both idempotent:
#   1. every prerelease whose base version is strictly lower than the
#      latest stable release is deleted (stable 1.30.3.3 kills every
#      1.30.x prerelease; equal-base ones such as 1.30.3.3-rc.1 stay);
#   2. for the remaining base versions (>= stable) only the newest
#      KEEP_PER_BASE prereleases of each base version survive
#      (1.31.0-alpha.1..8 keeps alpha.7 and alpha.8).
# Only the GitHub release objects are deleted; git tags are kept on
# purpose so release history stays browsable. Stable releases and
# drafts are never touched.
# Usage: cleanup-prereleases.sh [KEEP_PER_BASE]   (default: 2)
set -euo pipefail

KEEP_PER_BASE="${1:-2}"

# Newest first: ISO timestamps sort lexicographically.
data=$(gh release list --limit 200 \
  --json tagName,isPrerelease,isDraft,publishedAt \
  --jq '.[] | select(.isDraft | not) | [.publishedAt, (.isPrerelease | tostring), .tagName] | @tsv' \
  | sort -r)

stable=$(awk -F'\t' '$2 == "false" {print $3; exit}' <<<"$data")
if [ -z "$stable" ]; then
  echo "no stable release found, nothing to clean"
  exit 0
fi
stable_version=${stable#v}
echo "latest stable: $stable ($stable_version), keep $KEEP_PER_BASE prerelease(s) per base version"

deleted=0

# Rule 1: prerelease base version strictly lower than the latest stable.
kept=""
while IFS=$'\t' read -r published is_pre tag; do
  [ -n "$tag" ] || continue
  [ "$is_pre" = "true" ] || continue
  base=${tag#v}
  base=${base%%-*}
  older=$(printf '%s\n%s\n' "$stable_version" "$base" | sort -V | head -1)
  if [ "$older" = "$base" ] && [ "$base" != "$stable_version" ]; then
    echo "delete (below stable $stable_version): $tag"
    gh release delete "$tag" --yes
    deleted=$((deleted + 1))
  else
    kept+="${published}"$'\t'"${tag}"$'\n'
  fi
done <<<"$data"

# Rule 2: per base version keep only the newest KEEP_PER_BASE entries.
# $kept is newest-first, so counting from the top keeps the fresh ones.
declare -A seen
while IFS=$'\t' read -r published tag; do
  [ -n "$tag" ] || continue
  base=${tag#v}
  base=${base%%-*}
  seen[$base]=$(( ${seen[$base]:-0} + 1 ))
  if (( seen[$base] > KEEP_PER_BASE )); then
    echo "delete (superseded within $base): $tag"
    gh release delete "$tag" --yes
    deleted=$((deleted + 1))
  fi
done <<<"$kept"

echo "cleanup done, deleted $deleted prerelease(s)"
