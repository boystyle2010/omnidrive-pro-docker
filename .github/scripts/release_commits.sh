#!/usr/bin/env bash
# Changelog lines: every commit since the last stable release, newest first, at most 40. Left out: merges, release commits,
# [skip ci] commits and the automatic titles of the GitHub website.
set -euo pipefail
LAST=$(git describe --tags --match 'v[0-9]*' --exclude '*-*' --abbrev=0 2>/dev/null || true)
git log --no-merges --pretty=%s "${LAST:+${LAST}..}HEAD" | tr -d '"`' \
    | grep -v -E -i '^(chore\(release\)|Add files via upload|(Update|Create|Delete|Rename) [^ ]+$)|\[(skip ci|ci skip|no ci|skip actions|actions skip)\]' \
    | sed -n '1,40s/^/- **Update:** /p' || true
