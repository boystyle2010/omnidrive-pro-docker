#!/usr/bin/env python3
"""WebDAV conformance test: runs litmus (the WebDAV test suite) against the real nginx WebDAV config from entrypoint.sh.

Needs nginx + libnginx-mod-http-fancyindex + libnginx-mod-http-dav-ext + litmus (apt). Sign-in goes through the same
auth_request path as in the container; the stand-in API accepts Basic auth for one user, like a file app (Finder,
Windows, rclone...) would send it.

  python3 .github/scripts/webdav_litmus.py            # runs every litmus suite, fails on an unexpected result

KNOWN lists the tests that may fail because of how nginx's dav + dav-ext modules (or one deliberate OmniDrive setting)
work. litmus versions differ (Ubuntu 24.04's has more tests than older ones), so a known test that passes is only
noted. Any other failure fails the check.
"""
import base64, os, re, shutil, subprocess, sys, tempfile, threading, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import nav_test as N

N.SITE_PORT = 18095              # own port: can run next to nav_test
USER, PASSWORD = "litmus", "litmus-pass"
BASIC = "Basic " + base64.b64encode(("%s:%s" % (USER, PASSWORD)).encode()).decode()

# Tests nginx (dav + dav-ext) does not pass, with the reason. Keyed "suite:test name".
KNOWN = {
    # OmniDrive config: "create_full_put_path on" (an upload into a new sub folder creates it), so PUT / MKCOL into a
    # missing folder succeed where RFC 4918 wants 409 (newer litmus only)
    "basic:put_no_parent": "config: create_full_put_path on",
    "basic:mkcol_no_parent": "config: create_full_put_path on",
    # dav-ext sends "DAV: 2" when locks are on, without "1": litmus then thinks it is no WebDAV server and skips the
    # lock tests. File apps used with OmniDrive so far (Files app, Finder, rclone) work with it.
    "basic:options": "dav-ext: DAV header is '2', not '1, 2'",
    "locks:options": "dav-ext: DAV header is '2', not '1, 2'",
    # nginx dav: COPY / MOVE with Overwrite: T onto an existing folder (or a folder onto a file) answers 409
    "copymove:copy_overwrite": "nginx dav: no overwrite of a collection",
    "copymove:move": "nginx dav: no overwrite of a collection",
    "copymove:move_coll": "nginx dav: no overwrite of a collection",
    # nginx dav: COPY of a folder with Depth: 0 copies its content too (newer litmus only)
    "copymove:copy_shallow": "nginx dav: Depth 0 COPY copies the content",
    # dav-ext does not check XML namespaces in a PROPFIND body, and has no PROPPATCH (dead properties)
    "props:propfind_invalid2": "dav-ext: no namespace check in PROPFIND body",
    "props:propset": "dav-ext: no PROPPATCH",
    "props:propmanyns": "dav-ext: no PROPPATCH",
    "props:propget": "dav-ext: no PROPPATCH, so the property is not there",
}


class Api(N.FakeApi):
    def do_GET(self):
        if self.path.startswith("/__wpro_api/auth_check"):
            ok = self.headers.get("Authorization") == BASIC
            return self._json(200 if ok else 401, {}, [("X-Wpro-User", USER)] if ok else [])
        return N.FakeApi.do_GET(self)
    do_HEAD = do_GET


def parse(out):
    """litmus output -> {"suite:name": "pass" | "FAIL" | "WARNING" | "SKIPPED"}. Keyed by name, not number: litmus
    versions number tests differently. A name that runs twice (propget) is FAIL if any run fails."""
    res, suite, last = {}, "", None
    for line in out.splitlines():
        m = re.match(r"-> running `([^']+)':", line)
        if m:
            suite = m.group(1)
            continue
        found = re.findall(r"(\d+)\.\s+([A-Za-z0-9_]+)\.*\s*(pass|FAIL|SKIPPED|WARNING)?", line)
        if found:
            n, name, r = found[-1]
            last = "%s:%s" % (suite, name)
            if r and res.get(last) != "FAIL":
                res[last] = r
        elif last and re.match(r"\s+\.+\s*FAIL", line):
            res[last] = "FAIL"
    return res


def main():
    if not shutil.which("litmus"):
        sys.exit("litmus not found (apt-get install litmus)")
    site = tempfile.mkdtemp(prefix="omni-litmus-")
    os.chmod(site, 0o755)
    nginx = None
    try:
        fi = os.path.join(site, "fancyindex")
        os.makedirs(fi)
        for d in ("data", "tmp", "www"):
            os.makedirs(os.path.join(site, d))
        www = os.path.join(site, "www")
        os.makedirs(os.path.join(www, "dav"))
        api = N.QuietServer(("127.0.0.1", 0), Api)
        threading.Thread(target=api.serve_forever, daemon=True).start()
        conf = os.path.join(site, "nginx.conf")
        text = N.nginx_conf(site, www, api.server_address[1], ingress=False)
        # litmus sends ~300 requests as fast as it can: the per-IP limit for wrong passwords (20/s, burst 40) would
        # answer 503 to some. Raise it here only; real clients are slower and the limit stays in the container.
        text = text.replace("rate=20r/s", "rate=2000r/s")
        open(conf, "w").write(text)
        t = subprocess.run(["nginx", "-t", "-c", conf, "-p", site], capture_output=True, text=True)
        if t.returncode:
            print(t.stderr)
            return 1
        nginx = subprocess.Popen(["nginx", "-c", conf, "-p", site, "-g", "daemon off;"])
        time.sleep(1)
        url = "http://127.0.0.1:%d/dav/" % N.SITE_PORT
        env = dict(os.environ, TESTS="basic copymove props locks http")
        p = subprocess.run(["litmus", "-k", url, USER, PASSWORD], capture_output=True, text=True, errors="replace", env=env, timeout=300,
                           cwd=site)   # litmus writes debug.log / child.log in its folder
        out = p.stdout + p.stderr
        print(out)
        res = parse(out)
        if len(res) < 40:
            print("litmus ran only %d tests: see the output above" % len(res))
            return 1
        print("litmus exit code %d" % p.returncode)
        bad = sorted(k for k, v in res.items() if v == "FAIL" and k not in KNOWN)
        fixed = sorted(k for k in KNOWN if res.get(k) == "pass")
        print("litmus: %d tests, %d pass, %d known failures, %d warnings" % (
            len(res), sum(v == "pass" for v in res.values()), sum(k in KNOWN for k in res), sum(v == "WARNING" for v in res.values())))
        for k in bad:
            print("UNEXPECTED FAIL:", k)
        for k in fixed:
            print("note: known failure passes with this litmus / nginx:", k)
        if bad:
            return 1
        print("WebDAV litmus test PASSED")
        return 0
    finally:
        if nginx:
            nginx.terminate()
            nginx.wait(10)
        shutil.rmtree(site, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
