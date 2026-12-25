#!/usr/bin/env python3
"""Tests of the release scripts: release_state.sh, release_commits.sh, commit_to_main.py, publish_release.sh and the age rule of update_actions.py.
A local bare repository is "GitHub"; a small server stands in for its commit API, stubs for docker and gh.

  python3 .github/scripts/release_test.py
"""
import base64, datetime, http.server, importlib.util, json, os, shutil, subprocess, sys, tempfile, threading

HERE = os.path.dirname(os.path.abspath(__file__))
FAILS = []


def check(name, ok, info=""):
    print(("  ok   " if ok else "  FAIL ") + name + ("" if ok else "\n" + str(info)[-1500:]))
    if not ok:
        FAILS.append(name)


class Repo:
    def __init__(self, base):
        self.d = d = tempfile.mkdtemp(dir=base)
        self.log, self.gh_race, self.fail_once = d + "/log", None, False
        open(self.log, "w").close()
        self.git("init", "-q", "--bare", "-b", "main", d + "/origin", cwd=d)
        self.git("clone", "-q", d + "/origin", d + "/w", cwd=d)
        self.write({"Dockerfile": 'ARG APP_VERSION="1.0.0"\n', "entrypoint.sh": "1\n", "old": "x\n", "README.md": "1\n", "vendor-fetch.sh": "1\n",
                    "CHANGELOG.md": "# Changelog\n\n## 1.0.0\nfirst\n\n---\n\n## 0.9\nold\n"})
        self.commit("first")
        self.git("tag", "v1.0.0")
        os.makedirs(d + "/bin")
        for n, body in {"docker": 'echo "docker $*" >> "$LOG"; [ ! -e "$LOG.nodocker" ]',
                        "gh": 'echo "gh $*" >> "$LOG"; [ "$2" != view ]'}.items():
            open(d + "/bin/" + n, "w").write("#!/bin/bash\n" + body + "\n")
            os.chmod(d + "/bin/" + n, 0o755)
        repo = self

        class Api(http.server.BaseHTTPRequestHandler):
            def log_message(self, *a): pass

            def do_POST(self):
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                code, res = repo.api(body["variables"]["input"])
                self.send_response(code); self.end_headers(); self.wfile.write(json.dumps(res).encode())
        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Api)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def git(self, *a, cwd=None):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "init.defaultBranch=main", *a], cwd=cwd or self.d + "/w",
                              check=True, capture_output=True, text=True).stdout.strip()

    def write(self, files, where="w"):
        for p, t in files.items():
            p = os.path.join(self.d, where, p)
            os.makedirs(os.path.dirname(p), exist_ok=True)
            open(p, "w").write(t)

    def commit(self, msg, push=True):
        self.git("add", "-A"); self.git("commit", "-qm", msg)
        if push:
            self.git("push", "-q", "origin", "main")

    def someone_pushes(self, path):
        d = tempfile.mkdtemp(dir=self.d)
        self.git("clone", "-q", self.d + "/origin", d, cwd=self.d)
        self.write({path: "theirs\n"}, d)
        self.git("add", "-A", cwd=d); self.git("commit", "-qm", "theirs", cwd=d); self.git("push", "-q", "origin", "main", cwd=d)

    def api(self, inp):
        """createCommitOnBranch"""
        if self.fail_once:
            self.fail_once = False
            return 502, {}
        if self.gh_race:
            self.someone_pushes(self.gh_race); self.gh_race = None
        head = self.git("rev-parse", "main", cwd=self.d + "/origin")
        if inp["expectedHeadOid"] != head:
            return 200, {"errors": [{"type": "STALE_DATA"}]}
        d = tempfile.mkdtemp(dir=self.d)
        self.git("clone", "-q", self.d + "/origin", d, cwd=self.d)
        for a in inp["fileChanges"].get("additions", []):
            os.makedirs(os.path.dirname(os.path.join(d, a["path"])), exist_ok=True)
            open(os.path.join(d, a["path"]), "wb").write(base64.b64decode(a["contents"]))
        for a in inp["fileChanges"].get("deletions", []):
            os.remove(os.path.join(d, a["path"]))
        self.git("add", "-A", cwd=d); self.git("commit", "-qm", inp["message"]["headline"], cwd=d); self.git("push", "-q", "origin", "main", cwd=d)
        oid = self.git("rev-parse", "HEAD", cwd=d)
        open(self.log, "a").write("COMMIT %s\n" % oid)
        return 200, {"data": {"createCommitOnBranch": {"commit": {"oid": oid, "url": "test:" + oid}}}}

    def run(self, *cmd, **env):
        e = dict(os.environ, PATH=self.d + "/bin:" + os.environ["PATH"], LOG=self.log, TOKEN="t", GH_TOKEN="t", GITHUB_REPOSITORY="o/r", no_proxy="*",
                 GITHUB_GRAPHQL_URL="http://127.0.0.1:%d/" % self.server.server_port, RETRY_SECONDS="0", GITHUB_OUTPUT=self.d + "/output",
                 GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.invalid", **env)
        return subprocess.run([cmd[0], os.path.join(HERE, cmd[1]), *cmd[2:]], cwd=self.d + "/w", env=e, capture_output=True, text=True)

    def state(self):
        r = self.run("bash", "release_state.sh")
        return r.stdout.strip() or r.stderr

    def main_files(self):
        return self.git("ls-tree", "-r", "--name-only", "main", cwd=self.d + "/origin").split("\n")

    def publish(self, version="1.0.1"):
        return self.run("bash", "publish_release.sh", IMAGE="ghcr.io/o/r", VERSION=version, COMMIT_MSG="release")

    def show(self, path):
        return self.git("show", "main:" + path, cwd=self.d + "/origin")


def state_tests(base):
    r = Repo(base)
    check("state: nothing since the release", r.state() == "same", r.state())
    r.write({"README.md": "2\n", ".github/.keepalive": "now\n"}); r.commit("docs")
    check("state: only README.md and keep-alive", r.state() == "same", r.state())
    r.write({"entrypoint.sh": "2\n"}); r.commit("fix"); r.write({"README.md": "3\n"}); r.commit("last commit is about something else")
    check("state: change in an earlier commit of the push", r.state() == "changed", r.state())
    r.write({"Dockerfile": 'ARG APP_VERSION="1.1.0"\n'}); r.commit("by hand"); r.write({"entrypoint.sh": "3\n"}); r.commit("more")
    check("state: version raised by hand in an earlier commit", r.state() == "new", r.state())
    r = Repo(base)
    r.write({"entrypoint.sh": "2\n"}); r.commit("docs [skip ci]"); r.write({"README.md": "2\n"}); r.commit("other")
    check("state: only [skip ci] commits", r.state() == "held", r.state())
    r.write({"entrypoint.sh": "3\n"}); r.commit("fix"); r.write({"entrypoint.sh": "4\n"}); r.commit("docs [skip ci]")
    check("state: a fix between [skip ci] commits", r.state() == "changed", r.state())
    r = Repo(base)
    r.write({"Dockerfile": 'ARG APP_VERSION="1.0.1"\n'})
    check("state: looks at the commit, not at the edited working tree", r.state() == "same", r.state())


def notes_tests(base):
    r = Repo(base)
    notes = lambda: r.run("bash", "release_commits.sh")
    check("changelog: no commit since the release", notes().returncode == 0 and notes().stdout == "", notes())
    r.git("checkout", "-q", "-b", "fix")
    r.write({"entrypoint.sh": "2\n"}); r.commit("Refuse the start without an `admin`", push=False)
    r.git("tag", "v1.0.1-beta.3")
    r.write({"entrypoint.sh": "3\n"}); r.commit("FTP: ten ports", push=False)
    r.git("checkout", "-q", "main")
    r.write({"b": "1\n"}); r.commit("typo in docs [skip ci]"); r.write({"b": "2\n"}); r.commit("Update entrypoint.sh"); r.write({"b": "3\n"}); r.commit("Update the login page")
    r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #1", "fix")
    r.write({"b": "4\n"}); r.commit("chore(release): v0 [skip ci]")
    check("changelog: every commit since the stable release, also from a merged branch and before a beta tag; no noise",
          sorted(notes().stdout.strip().split("\n")) == ["- **Update:** FTP: ten ports", "- **Update:** Refuse the start without an admin", "- **Update:** Update the login page"], notes())


def commit_tests(base):
    r = Repo(base)
    os.remove(r.d + "/w/old")
    r.write({"entrypoint.sh": "2\n", "new dir/đ.txt": "new\n", "README.md": "not mine\n"})
    p = r.run("python3", "commit_to_main.py", "msg", "entrypoint.sh", "old", "new dir")
    files = r.main_files()
    check("commit: edited, new and deleted files", p.returncode == 0 and "old" not in files and any("new dir" in f for f in files) and r.show("entrypoint.sh") == "2", p.stderr)
    check("commit: prints the new id, leaves other paths alone", p.stdout.strip() == r.git("rev-parse", "main", cwd=r.d + "/origin") and r.show("README.md") == "1", p.stdout)
    r = Repo(base)
    p = r.run("python3", "commit_to_main.py", "msg", "entrypoint.sh")
    check("commit: nothing changed", p.returncode == 0 and not p.stdout, p.stderr)
    r.write({"entrypoint.sh": "2\n"}); r.fail_once = True
    p = r.run("python3", "commit_to_main.py", "msg", "entrypoint.sh")
    check("commit: tries again after a server error", p.returncode == 0 and p.stdout, p.stderr)
    for path in ("Dockerfile", "somewhere/else"):
        for when in ("before", "at the moment of"):
            r = Repo(base)
            r.write({"Dockerfile": "mine\n"})
            if when == "before":
                r.someone_pushes(path)
            else:
                r.gh_race = path
            p = r.run("python3", "commit_to_main.py", "msg", "Dockerfile")
            check("commit: a push of %s %s the commit stops it" % (path, when), p.returncode == 3 and not p.stdout
                  and r.show(path) == "theirs" and r.show("Dockerfile") != "mine", (p.returncode, p.stderr))


def publish_tests(base):
    release = {"Dockerfile": 'ARG APP_VERSION="1.0.1"\n', "CHANGELOG.md": "# Changelog\n\n## 1.0.1\nsecond\n\n---\n\n## 1.0.0\nfirst\n"}
    r = Repo(base)
    r.write(release)
    p = r.publish()
    log = open(r.log).read().split("\n")
    oid = r.git("rev-parse", "main", cwd=r.d + "/origin")
    check("release: commit, then :latest, then the GitHub release", p.returncode == 0 and [l.split(" --title")[0] for l in log if l] == [
        "COMMIT " + oid, "docker buildx imagetools create --prefer-index=false --tag ghcr.io/o/r:latest ghcr.io/o/r:1.0.1",
        "gh release view v1.0.1", "gh release create v1.0.1"], p.stderr + "\n".join(log))
    check("release: the tag is the release commit", r.git("rev-parse", "v1.0.1", cwd=r.d + "/origin") == oid)
    check("release: afterwards nothing to do", r.state() == "same", r.state())

    r = Repo(base)
    r.write(release); r.someone_pushes("somewhere/else")
    p = r.publish()
    check("release: main moved: no commit, no :latest, no tag", p.returncode == 3 and not open(r.log).read() and "v1.0.1" not in r.git("tag", cwd=r.d + "/origin"), p.stderr)

    r = Repo(base)
    r.write(release); open(r.log + ".nodocker", "w").close()
    p = r.publish()
    check("release: :latest failed: no tag, so the next run releases again", p.returncode != 0 and r.state() == "new", (p.returncode, r.state()))


def action_tests():
    spec = importlib.util.spec_from_file_location("ua", HERE + "/update_actions.py")
    ua = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(ua)
    now = datetime.datetime.now(datetime.timezone.utc)
    rel = lambda days, **k: dict({"draft": False, "prerelease": False, "published_at": (now - datetime.timedelta(days=days)).strftime("%Y-%m-%dT%H:%M:%SZ")}, **k)
    old, d = os.getcwd(), tempfile.mkdtemp()
    real = ua.urllib.request.urlopen
    try:
        os.chdir(d)
        os.makedirs(".github/workflows")
        ua.FILES = [".github/workflows/x.yml"]

        def result(releases, current="v1.0.0"):
            open(".github/workflows/x.yml", "w").write("jobs:\n  j:\n    steps:\n      - uses: o/act@%s # %s\n" % ("0" * 40, current))
            shas = {t: "%040x" % (i + 1) for i, t in enumerate(releases)}
            ua.subprocess.check_output = lambda *a, **k: "".join("%s\trefs/tags/%s\n" % (s, t) for t, s in shas.items())
            ua.action_meta = lambda *a: {"runs": {"using": "node24"}, "inputs": {}, "outputs": {}}

            def urlopen(req, timeout=0):
                r = releases[req.full_url.rsplit("/", 1)[1]]
                if r is None:
                    raise OSError("404")
                class R:
                    __enter__ = lambda s: s
                    __exit__ = lambda s, *a: None
                    read = lambda s, *a: json.dumps(r).encode()
                return R()
            ua.urllib.request.urlopen = urlopen
            import contextlib, io
            out = io.StringIO()
            with contextlib.redirect_stdout(out):
                ua.main()
            res = json.loads(out.getvalue())
            text = open(".github/workflows/x.yml").read()
            return [u["to"] for u in res["updated"]], [s["to"] for s in res["skipped"]], [t for t in shas if shas[t] in text]
        check("actions: 8 days old: taken", result({"v1.0.0": rel(90), "v1.1.0": rel(8)}) == (["v1.1.0"], [], ["v1.1.0"]))
        check("actions: 6 days old: waits", result({"v1.0.0": rel(90), "v1.1.0": rel(6)}) == ([], ["v1.1.0"], []))
        check("actions: newest too young: the one before it", result({"v1.1.0": rel(20), "v1.10.0": rel(1), "v1.2.0": rel(10)}) == (["v1.2.0"], ["v1.10.0"], ["v1.2.0"]))
        check("actions: tag without a release, pre-release: not taken", result({"v1.1.0": None, "v1.2.0": rel(30, prerelease=True)}) == ([], ["v1.2.0", "v1.1.0"], []))
        check("actions: never goes back", result({"v1.1.0": rel(20)}, "v1.2.0") == ([], [], []))
    finally:
        ua.urllib.request.urlopen = real
        os.chdir(old)
        shutil.rmtree(d)


if __name__ == "__main__":
    base = tempfile.mkdtemp(prefix="rel-")
    try:
        state_tests(base); notes_tests(base); commit_tests(base); publish_tests(base); action_tests()
    finally:
        shutil.rmtree(base, ignore_errors=True)
    print("RELEASE TEST " + ("FAILED: %d check(s)" % len(FAILS) if FAILS else "PASSED"))
    sys.exit(1 if FAILS else 0)
