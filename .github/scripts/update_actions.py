#!/usr/bin/env python3
"""Nâng các GitHub Action (ghim theo commit SHA) lên bản phát hành mới nhất, có kiểm tra tương thích.

Tìm các dòng `uses: owner/repo@<sha40> # vX.Y.Z` trong .github/workflows/*.yml. Với mỗi action:
  * lấy tag phát hành vX.Y.Z mới nhất (git ls-remote) đã phát hành ít nhất MIN_AGE_DAYS ngày (theo GitHub Releases, không
    theo ngày của commit vì ngày đó tự đặt được) và commit SHA của nó: một bản bị cài mã độc thường bị phát hiện trong
    vài ngày đầu. Bản mới hơn nhưng chưa đủ ngày được báo trong "skipped";
  * đọc action.yml của bản mới: phải chạy node>=24 (hoặc composite/docker), còn đủ mọi input (`with:`)
    và output (`steps.<id>.outputs.<name>`) mà workflow đang dùng; không đạt -> giữ bản cũ và báo lại;
  * thay SHA + chú thích phiên bản trong mọi workflow.
In ra JSON {"updated": [...], "skipped": [...]} và sửa file tại chỗ.
"""
import datetime, glob, json, os, re, subprocess, urllib.request
import yaml

USES = re.compile(r"uses:\s*([\w.-]+/[\w.-]+)@([0-9a-f]{40})\s*#\s*(v\d+\.\d+\.\d+)")
TAG = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")
FILES = sorted(glob.glob(".github/workflows/*.yml") + glob.glob(".github/workflows/*.yaml"))


MIN_AGE_DAYS = 7


def version(tag):
    return tuple(int(x) for x in TAG.match(tag).groups())


def release_age(repo, tag):
    """Days since the release was published; None for a pre-release, or when there is no release or no answer."""
    req = urllib.request.Request(f"https://api.github.com/repos/{repo}/releases/tags/{tag}", headers={"Accept": "application/vnd.github+json"})
    if os.environ.get("GH_TOKEN"):
        req.add_header("Authorization", "Bearer " + os.environ["GH_TOKEN"])
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            rel = json.load(r)
        if rel["draft"] or rel["prerelease"]:
            return None
        at = datetime.datetime.fromisoformat(rel["published_at"].replace("Z", "+00:00"))
        return (datetime.datetime.now(datetime.timezone.utc) - at).total_seconds() / 86400
    except Exception:
        return None


def newer_tags(repo, current):
    """[(tag, commit SHA)] of the releases above `current`, newest first."""
    out = subprocess.check_output(["git", "ls-remote", "--tags", f"https://github.com/{repo}"], text=True, timeout=60)
    shas, peeled = {}, {}
    for line in out.splitlines():
        sha, ref = line.split("\t")
        name = ref.replace("refs/tags/", "")
        if name.endswith("^{}"):
            peeled[name[:-3]] = sha
        else:
            shas[name] = sha
    tags = sorted((t for t in shas if TAG.match(t) and version(t) > version(current)), key=version, reverse=True)
    return [(t, peeled.get(t, shas[t])) for t in tags]   # tag annotated -> lấy commit đã "peel"


def action_meta(repo, sha):
    for name in ("action.yml", "action.yaml"):
        try:
            with urllib.request.urlopen(f"https://raw.githubusercontent.com/{repo}/{sha}/{name}", timeout=30) as r:
                return yaml.safe_load(r.read())
        except Exception:
            continue
    return None


def usage(repo):
    """Các input và output mà workflow đang dùng với action này."""
    inputs, outputs = set(), set()
    for f in FILES:
        text = open(f, encoding="utf-8").read()
        for job in (yaml.safe_load(text).get("jobs") or {}).values():
            for st in job.get("steps") or []:
                if not str(st.get("uses", "")).startswith(repo + "@"):
                    continue
                inputs |= set((st.get("with") or {}).keys())
                if st.get("id"):
                    outputs |= set(re.findall(r"steps\.%s\.outputs\.([\w-]+)" % re.escape(st["id"]), text))
    return inputs, outputs


def node_ok(using):
    using = str(using or "").strip("'\"")
    m = re.match(r"node(\d+)$", using)
    return using in ("composite", "docker") or (m and int(m.group(1)) >= 24)


def main():
    found = {}
    for f in FILES:
        for repo, sha, ver in USES.findall(open(f, encoding="utf-8").read()):
            found[repo] = (sha, ver)
    updated, skipped = [], []
    for repo, (sha, ver) in sorted(found.items()):
        tag = new_sha = None
        for t, t_sha in newer_tags(repo, ver)[:10]:
            age = release_age(repo, t)
            if age is not None and age >= MIN_AGE_DAYS:
                tag, new_sha = t, t_sha
                break
            skipped.append({"action": repo, "to": t, "reason": "no published release found" if age is None else
                            "released %.1f days ago, waiting for %d" % (age, MIN_AGE_DAYS)})
        if not tag or new_sha == sha:
            continue
        meta = action_meta(repo, new_sha)
        if not meta:
            skipped.append({"action": repo, "to": tag, "reason": "action.yml not readable"}); continue
        problems = []
        if not node_ok((meta.get("runs") or {}).get("using")):
            problems.append("runtime %s" % (meta.get("runs") or {}).get("using"))
        used_in, used_out = usage(repo)
        problems += ["input '%s' removed" % i for i in sorted(used_in - set((meta.get("inputs") or {}).keys()))]
        problems += ["output '%s' removed" % o for o in sorted(used_out - set((meta.get("outputs") or {}).keys()))]
        if problems:
            skipped.append({"action": repo, "to": tag, "reason": "; ".join(problems)}); continue
        for f in FILES:
            text = open(f, encoding="utf-8").read()
            new = re.sub(r"(uses:\s*%s@)[0-9a-f]{40}(\s*#\s*)v\d+\.\d+\.\d+" % re.escape(repo), r"\g<1>%s\g<2>%s" % (new_sha, tag), text)
            if new != text:
                open(f, "w", encoding="utf-8").write(new)
        updated.append({"action": repo, "from": ver, "to": tag})
    print(json.dumps({"updated": updated, "skipped": skipped}))


if __name__ == "__main__":
    main()
