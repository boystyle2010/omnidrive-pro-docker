#!/usr/bin/env bash
# Last step of a release, after the image was pushed with its version tag only:
#   1. commit the new version to main (refused when main moved during the build: nothing after it runs)
#   2. point :latest at the image: a plain copy with the same digest
#   3. git tag + GitHub release on exactly that commit
# Fails after 1: the version has no tag, so the next run releases it again (release_state.sh: new).
#
# Environment: IMAGE, VERSION, COMMIT_MSG, GH_TOKEN
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)

PATHS=(Dockerfile CHANGELOG.md README.md vendor-fetch.sh)
# Keep-alive (đặt tại .github/.keepalive để GITHUB_TOKEN được phép ghi)
if [ $(( ($(date +%s) - $(git log -1 --format=%ct)) / 86400 )) -ge 45 ]; then
    echo "Last automated keep-alive check: $(date -u '+%Y-%m-%d %H:%M:%S UTC')" > .github/.keepalive
    PATHS+=(.github/.keepalive)
fi

OID=$(TOKEN="$GH_TOKEN" python3 "$HERE/commit_to_main.py" "$COMMIT_MSG" "${PATHS[@]}")
if [ -n "$OID" ]; then
    git fetch -q --no-tags origin main
    git checkout -q -f -B main "$OID"
else
    OID=$(git rev-parse HEAD)
fi

docker buildx imagetools create --prefer-index=false --tag "${IMAGE}:latest" "${IMAGE}:${VERSION}"

NOTES=$(mktemp)
python3 - > "$NOTES" <<'PY'
import re
text = re.sub(r"^#\s+Changelog\s*", "", open("CHANGELOG.md", encoding="utf-8").read(), flags=re.I).strip()
print(text.split("\n---\n")[0].strip())
PY
TAG="v${VERSION}"
git tag -f "$TAG" "$OID"
git push origin "refs/tags/${TAG}" --force
if gh release view "$TAG" >/dev/null 2>&1; then
    gh release edit "$TAG" --title "OmniDrive Pro Docker ${TAG}" --notes-file "$NOTES" --latest
else
    gh release create "$TAG" --title "OmniDrive Pro Docker ${TAG}" --notes-file "$NOTES" --latest
fi
