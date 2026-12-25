#!/usr/bin/env python3
"""Commits changes of the working tree to main through the GitHub API (a signed, "Verified" commit).

  TOKEN=... commit_to_main.py "<commit message>" <path> [<path>...]

Everything that changed below the given paths is committed: edited, new and deleted files. The id of the new commit is
printed on stdout (nothing when there was no change), messages go to stderr.

The commit is only accepted on top of the commit that was checked out. When main got any other commit in the meantime,
nothing is committed or overwritten and the exit code is 3.
Files in .github/workflows/ need a token with the Workflows permission (the default GITHUB_TOKEN has none).
"""
import base64, json, os, subprocess, sys, time, urllib.error, urllib.request


def git(*args):
    return subprocess.check_output(["git", *args]).decode()


def log(*args):
    print(*args, file=sys.stderr, flush=True)


def main():
    msg, paths = sys.argv[1], sys.argv[2:]
    if not paths:
        sys.exit("no paths given")
    token, repo = os.environ["TOKEN"], os.environ["GITHUB_REPOSITORY"]
    url = os.environ.get("GITHUB_GRAPHQL_URL") or "https://api.github.com/graphql"
    git("add", "-A", "--", *paths)
    parts = git("diff", "--cached", "--no-renames", "--name-status", "-z", "HEAD", "--", *paths).split("\0")
    additions, deletions = [], []
    for state, path in zip(parts[0::2], parts[1::2]):
        if state == "D":
            deletions.append({"path": path})
        else:
            with open(path, "rb") as f:
                additions.append({"path": path, "contents": base64.b64encode(f.read()).decode()})
    if not additions and not deletions:
        log("Nothing to commit.")
        return 0
    changes = {k: v for k, v in (("additions", additions), ("deletions", deletions)) if v}
    base = git("rev-parse", "HEAD").strip()
    query = "mutation($input: CreateCommitOnBranchInput!) { createCommitOnBranch(input: $input) { commit { oid url } } }"
    for attempt in range(1, 4):
        try:
            git("fetch", "-q", "--no-tags", "origin", "main")
            if git("rev-parse", "FETCH_HEAD").strip() != base:
                log("::error::Not committed: main got another commit during this run. Its own run releases it; if it started none "
                    "([skip ci], README only), use 'Run workflow', not 'Re-run jobs' (it would use the old commit again).")
                return 3
            body = {"query": query, "variables": {"input": {
                "branch": {"repositoryNameWithOwner": repo, "branchName": "main"},
                "message": {"headline": msg}, "expectedHeadOid": base, "fileChanges": changes}}}
            req = urllib.request.Request(url, data=json.dumps(body).encode(), method="POST", headers={
                "Authorization": "Bearer " + token, "Content-Type": "application/json",
                "Accept": "application/vnd.github+json", "User-Agent": "omnidrive-maintenance-bot"})
            with urllib.request.urlopen(req, timeout=60) as r:
                res = json.load(r)
            if not res.get("errors"):
                commit = res["data"]["createCommitOnBranch"]["commit"]
                log("Committed:", commit["url"])
                print(commit["oid"])
                return 0
            why = res["errors"]
        except urllib.error.HTTPError as e:
            why = "HTTP %d: %s" % (e.code, e.read().decode("utf-8", "ignore")[:500])
        except (OSError, subprocess.CalledProcessError) as e:
            why = e
        log("Attempt %d failed: %s" % (attempt, why))
        time.sleep(attempt * float(os.environ.get("RETRY_SECONDS", "5")))
    return 1


if __name__ == "__main__":
    sys.exit(main())
