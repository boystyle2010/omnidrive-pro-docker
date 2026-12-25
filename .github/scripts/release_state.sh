#!/usr/bin/env bash
# release_state.sh: what the checked out commit (not the working tree) needs.
#   new      APP_VERSION in the Dockerfile has no tag yet: set by hand, or its release did not finish
#   changed  files changed since that version was released: it needs a new version
#   held     the same, but every commit that did it says [skip ci]: a scheduled run does not release it by itself; it
#            goes out with the next push, "Run workflow" or upstream update, whichever comes first
#   same     nothing to release (README.md and .github/.keepalive do not count, like paths-ignore of the workflow)
# Compared with the tag, not with HEAD~1: a push of several commits cannot be missed, and a push whose run failed is
# released by the next scheduled run. Needs the full history and the tags (fetch-depth: 0).
set -euo pipefail
PATHS=(. ':!README.md' ':!.github/.keepalive')
VER=$(git show HEAD:Dockerfile | grep -oP '^ARG APP_VERSION="?\K[0-9][^"\s]*' | head -n1)
TAG="refs/tags/v${VER}"
if ! git rev-parse -q --verify "${TAG}^{commit}" >/dev/null; then echo new
elif git diff --quiet "$TAG" HEAD -- "${PATHS[@]}"; then echo same
else
    ALL=$(git rev-list --count "$TAG..HEAD" -- "${PATHS[@]}")
    SKIP=$(git rev-list --count -E -i --grep='\[(skip ci|ci skip|no ci|skip actions|actions skip)\]' "$TAG..HEAD" -- "${PATHS[@]}")
    if [ "$ALL" -gt 0 ] && [ "$ALL" = "$SKIP" ]; then echo held; else echo changed; fi
fi
