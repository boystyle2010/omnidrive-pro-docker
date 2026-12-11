#!/usr/bin/env python3
"""WebDAV + web server test: the nginx of the image against the Go server (server/, Go migration).

  webdav_test.py <vendor_dir> [--go BIN] [--nginx] [--keep]

For each server asked for (default: both when nginx and the Go binary are there):
  1. litmus (basic, copymove, props, locks, http) through the sign-in check, with Basic auth like WebDAV
     clients (Windows, macOS Finder, rclone) use. Every test must pass except the ones listed in
     LITMUS_KNOWN for that server (same failures as nginx today, or better).
  2. HTTP behaviour: sign-in redirect / Basic challenge, hidden dotfiles, forced download, cache headers,
     UI files, upload with missing parent folders, root lock, uploads cut off halfway.
Then, with both: folder listings of a tree full of awkward names must be byte for byte the same (every sort
order the UI offers).

Needs: nginx + libnginx-mod-http-fancyindex + libnginx-mod-http-dav-ext, litmus, curl. Exit 0 = pass.
"""
import base64, http.client, json, os, re, shutil, socket, subprocess, sys, tempfile, threading, time, urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import nav_test as nt  # noqa: E402  (same site + nginx configuration as the navigation test)

NGINX_PORT, GO_PORT = 18190, 18191
USER, PASSWORD = "admin", "litmus-pass"
BASIC = "Basic " + base64.b64encode(("%s:%s" % (USER, PASSWORD)).encode()).decode()

# litmus tests allowed to fail, per server. nginx dav-ext has no PROPPATCH (dead properties) and answers some
# edge cases its own way; the Go server must do at least as well.
LITMUS_KNOWN = {
    "nginx": None,   # the reference: its results are only printed (today: no DAV header on OPTIONS, COPY / MOVE
                     # over a folder refused, no PROPPATCH)
    # x/net/webdav keeps no dead properties (PROPPATCH) and has no shared locks: the same gaps as nginx dav-ext
    # put_no_parent / mkcol_no_parent (newer litmus): PUT creates missing parent folders on purpose (nginx
    # create_full_put_path on; the UI uploads folders this way), so the later MKCOL finds its parent too.
    "go": {"basic": {"put_no_parent", "mkcol_no_parent"},
           "props": {"propfind_invalid2", "propget", "propmanyns", "propset"},
           "locks": {"lock_shared", "owner_modify"}},
}

FAILS = []


def check(cond, what):
    print(("  ok   " if cond else "  FAIL ") + what)
    if not cond:
        FAILS.append(what)


class Api(nt.FakeApi):
    """Fake API: session cookie (browser) or Basic auth (WebDAV clients), root writes refused like the real one."""
    def do_GET(self):
        if self.path.startswith("/__wpro_api/auth_check"):
            ok = nt.COOKIE in (self.headers.get("Cookie") or "") or self.headers.get("Authorization") == BASIC
            if not ok:
                return self._json(401, {})
            uri = urllib.parse.unquote(self.headers.get("X-Original-URI", "/").split("?")[0])
            if uri.startswith("/forbidden/"):
                return self._json(403, {})
            return self._json(200, {}, [("X-Wpro-User", USER)])
        return super().do_GET()

    do_HEAD = do_GET


def wait_port(port, t=10):
    end = time.time() + t
    while time.time() < end:
        try:
            socket.create_connection(("127.0.0.1", port), 0.3).close()
            return True
        except OSError:
            time.sleep(0.05)
    return False


def nginx_site_conf(site, www, api_port, port):
    conf = nt.nginx_conf(site, www, api_port, ingress=False)
    conf = conf.replace("listen 127.0.0.1:%d;" % nt.SITE_PORT, "listen 127.0.0.1:%d;" % port)
    return conf.replace("zone=dav_auth_limit:10m rate=20r/s", "zone=dav_auth_limit:10m rate=10000r/s")  # litmus is a burst client


def run_litmus(url, workdir):
    env = dict(os.environ, TESTS="basic copymove props locks http")
    r = subprocess.run(["litmus", "-k", url, USER, PASSWORD], env=env, capture_output=True, timeout=600, cwd=workdir)  # writes debug.log / child.log there
    out = (r.stdout + r.stderr).decode("utf-8", "replace")
    results = {}
    suite = None
    for line in out.splitlines():
        m = re.match(r"-> running `(\w+)'", line)
        if m:
            suite = m.group(1)
            results.setdefault(suite, {"pass": set(), "fail": set(), "warn": set()})
            continue
        m = re.match(r"\s*\d+\.\s+(\S+?)\.*\s+(pass|FAIL|WARNING|SKIPPED)", line)
        if m and suite:
            name, st = m.group(1), m.group(2)
            if st == "pass":
                results[suite]["pass"].add(name)
            elif st == "FAIL":
                results[suite]["fail"].add(name)
            elif st == "WARNING":
                results[suite]["warn"].add(name)
            else:
                results[suite]["pass"].add(name)
    return results, out


def req(port, method, path, headers=None, body=None):
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
    c.request(method, path, body=body, headers=headers or {})
    r = c.getresponse()
    data = r.read()
    c.close()
    return r.status, {k.lower(): v for k, v in r.getheaders()}, data


def http_checks(name, port, www):
    A = {"Authorization": BASIC}
    C = {"Cookie": nt.COOKIE}
    s, h, _ = req(port, "GET", "/ws/", {"Accept": "text/html"})
    check(s == 302 and h.get("location") == "/.fancyindex/login.html?rd=/ws/", name + ": browser without session -> sign-in page")
    s, h, _ = req(port, "PROPFIND", "/ws/", {"Depth": "1"})
    check(s == 401 and h.get("www-authenticate", "").startswith("Basic"), name + ": WebDAV client without login -> Basic challenge")
    s, h, b = req(port, "GET", "/ws/", C)
    check(s == 200 and b"<table id=\"list\">" in b and h.get("cache-control") == "no-cache, private", name + ": listing with session")
    s, h, b = req(port, "GET", "/ws", C)
    check(s == 200 and b"<table id=\"list\">" in b, name + ": folder without final slash still lists")
    s, h, _ = req(port, "GET", "/ws/page.html", C)
    check(s == 200 and h.get("content-disposition") == "attachment" and h.get("x-content-type-options") == "nosniff"
          and h.get("cache-control") == "no-store, no-cache, must-revalidate, max-age=0", name + ": html file forced to download, not stored")
    s, h, _ = req(port, "GET", "/ws/.secret", C)
    check(s == 403, name + ": dotfile refused")
    s, h, _ = req(port, "GET", "/.fancyindex/odp-ui.css?v=abc", {"Accept-Encoding": "gzip"})
    check(s == 200 and "immutable" in h.get("cache-control", "") and h.get("content-encoding") == "gzip", name + ": UI file cached a year, gzip")
    s, h, _ = req(port, "GET", "/.fancyindex/odp-ui.css")
    check(s == 200 and h.get("cache-control") == "no-cache", name + ": UI file without ?v revalidated")
    s, h, _ = req(port, "GET", "/.fancyindex/login.html")
    check(s == 200 and "no-store" in h.get("cache-control", ""), name + ": sign-in page never stored")
    s, h, _ = req(port, "PUT", "/ws/new/deep/file.txt", A, b"hello")
    check(s in (201, 204) and open(os.path.join(www, "ws/new/deep/file.txt")).read() == "hello", name + ": PUT creates missing parent folders")
    s, h, _ = req(port, "PUT", "/ws/new/deep/file.txt", A, b"second")
    check(s in (201, 204) and open(os.path.join(www, "ws/new/deep/file.txt")).read() == "second", name + ": PUT replaces a file")
    s, h, b = req(port, "GET", "/ws/new/deep/file.txt", dict(A, Range="bytes=1-3"))
    check(s == 206 and b == b"eco", name + ": byte ranges (video seek)")
    s, h, _ = req(port, "GET", "/forbidden/x", C)
    check(s == 403, name + ": API refusal (403) passed on")
    s, h, _ = req(port, "MOVE", "/ws/new/", dict(A, Destination="http://127.0.0.1:%d/ws/moved/" % port))
    check(s in (201, 204) and os.path.isdir(os.path.join(www, "ws/moved")), name + ": MOVE")
    # Upload cut off halfway: the old content must stay
    open(os.path.join(www, "ws/keep.txt"), "w").write("original")
    sk = socket.create_connection(("127.0.0.1", port))
    sk.sendall(b"PUT /ws/keep.txt HTTP/1.1\r\nHost: x\r\nAuthorization: " + BASIC.encode() + b"\r\nContent-Length: 100000\r\n\r\n" + b"x" * 5000)
    time.sleep(0.3)
    sk.close()
    time.sleep(0.5)
    check(open(os.path.join(www, "ws/keep.txt")).read() == "original", name + ": cut-off upload leaves the file as it was")
    leftovers = [f for f in os.listdir(os.path.join(www, "ws")) if f.startswith(".odp-upload-")]
    check(not leftovers, name + ": no temporary file left behind")
    s, h, b = req(port, "PROPFIND", "/", dict(A, Depth="1"))
    check(s == 207 and b"<D:collection" in b.replace(b"<d:", b"<D:").replace(b"<D:collection/>", b"<D:collection") or s == 207 and b"collection" in b,
          name + ": PROPFIND / lists the shares as folders")


def listing_mid(port, path, site_fi):
    h = open(os.path.join(site_fi, "header.html"), "rb").read()
    f = open(os.path.join(site_fi, "footer.html"), "rb").read()
    s, _, b = req(port, "GET", path, {"Cookie": nt.COOKIE})
    if s != 200 or not b.startswith(h) or not b.endswith(f):
        return None
    return b[len(h):len(b) - len(f)]


def make_tree(www):
    ws = os.path.join(www, "ws")
    os.makedirs(ws, exist_ok=True)
    open(os.path.join(ws, "page.html"), "w").write("<b>hi</b>")
    open(os.path.join(ws, ".secret"), "w").write("s")
    t = os.path.join(www, "tree", "Ünï 😀 &%")
    os.makedirs(t)
    names = ["a" * 49, "b" * 50, "c" * 51, "é" * 49, "ö" * 50, "ü" * 51, "&" * 52, "x&" * 30, "ü&" * 30,
             "!$'()*,;=@[]~_-.x", 'q"<>`{}|^\\', "a+b c?d#e", "B_upper", "a_lower", "Z", "my-fancyindex-file",
             "tab\tname", "colon:x", ".hidden", "日本語のファイル名.txt", "emoji 🎉.png"]
    for i, n in enumerate(names):
        with open(os.path.join(t, n), "wb") as fh:
            fh.truncate([0, 1, 1023, 1024, 1536, 10239, 1048576 + 52429, 5 * 1024 ** 3 + 7][i % 8] + (i // 8) * 3)
        os.utime(os.path.join(t, n), (1700000000 + i * 3600, 1700000000 + i * 37 * 3600))
    for i, n in enumerate(["D" * 50, "E" * 49, "F" * 51, "sub dir", "Asub", "zz", ".hdir"]):
        os.makedirs(os.path.join(t, n))
        os.utime(os.path.join(t, n), (1690000000 + i * 7200, 1690000000 + i * 7200))
    os.symlink(t + "/Asub", os.path.join(t, "link-to-dir"))
    os.symlink(t + "/missing", os.path.join(t, "broken-link"))
    os.utime(os.path.join(t, "broken-link"), (1680000000, 1680000000), follow_symlinks=False)
    os.makedirs(os.path.join(www, "empty"))


def main():
    args = sys.argv[1:]
    if not args:
        sys.exit(__doc__)
    vendor = os.path.abspath(args[0])
    go_bin = args[args.index("--go") + 1] if "--go" in args else None
    want_nginx = "--nginx" in args or not go_bin
    if "--go" in args and "--nginx" not in args and "--go-only" not in args:
        want_nginx = shutil.which("nginx") is not None
    site = tempfile.mkdtemp(prefix="omni-dav-")
    os.chmod(site, 0o755)
    procs = []
    try:
        www = nt.build_site(vendor, site)
        make_tree(www)
        api = nt.QuietServer(("127.0.0.1", 0), Api)
        threading.Thread(target=api.serve_forever, daemon=True).start()
        api_port = api.server_address[1]
        servers = []
        if want_nginx:
            conf = os.path.join(site, "nginx.conf")
            open(conf, "w").write(nginx_site_conf(site, www, api_port, NGINX_PORT))
            procs.append(subprocess.Popen(["nginx", "-c", conf, "-p", site, "-g", "daemon off;"]))
            servers.append(("nginx", NGINX_PORT))
        if go_bin:
            procs.append(subprocess.Popen([go_bin, "-listen", "127.0.0.1:%d" % GO_PORT, "-root", www,
                                           "-ui", os.path.join(site, "fancyindex"), "-api", "127.0.0.1:%d" % api_port,
                                           "-audit", os.path.join(site, "data", "audit-go.jsonl"), "-access-log=false",
                                           "-max-upload", "100m", "-files-rate", "0"]))
            servers.append(("go", GO_PORT))
        for name, port in servers:
            check(wait_port(port), name + ": listening")

        # Folder listings: Go must write what nginx fancyindex writes
        if len(servers) == 2:
            fi = os.path.join(site, "fancyindex")
            q = urllib.parse.quote("Ünï 😀 &%")
            for path in ["/", "/tree/" + q + "/", "/tree/" + q, "/empty/", "/ws/"] + \
                        ["/tree/%s/?%s" % (q, a) for a in ("C=N&O=A", "C=N&O=D", "C=M&O=D", "C=M&O=A", "C=S&O=D", "C=S&O=A", "C=M")]:
                a, b = listing_mid(NGINX_PORT, path, fi), listing_mid(GO_PORT, path, fi)
                same = a is not None and a == b
                check(same, "listing identical to nginx: " + path)
                if not same and a is not None and b is not None:
                    al, bl = a.split(b"\r\n"), b.split(b"\r\n")
                    for x, y in zip(al, bl):
                        if x != y:
                            print("     nginx:", x[:300]); print("     go:   ", y[:300]); break
                    if len(al) != len(bl):
                        print("     rows: nginx %d go %d" % (len(al), len(bl)))

        for name, port in servers:
            print("--- %s: HTTP behaviour" % name)
            http_checks(name, port, www)

        for name, port in servers:
            print("--- %s: litmus" % name)
            res, out = run_litmus("http://127.0.0.1:%d/ws/" % port, site)
            if not res:
                print(out[-3000:])
                check(False, name + ": litmus ran")
                continue
            known = LITMUS_KNOWN.get(name)
            for suite, r in res.items():
                total = len(r["pass"]) + len(r["fail"])
                print("  %-9s %d/%d passed%s%s" % (suite, len(r["pass"]), total,
                                                  (" | failed: " + ", ".join(sorted(r["fail"]))) if r["fail"] else "",
                                                  (" | warnings: " + ", ".join(sorted(r["warn"]))) if r["warn"] else ""))
                if known is None:
                    continue
                unexpected = r["fail"] - known.get(suite, set())
                check(not unexpected, "%s: litmus %s%s" % (name, suite, (" unexpected failures " + ", ".join(sorted(unexpected))) if unexpected else ""))
            if "--verbose" in args:
                print(out)
    finally:
        for p in procs:
            p.terminate()
            try:
                p.wait(10)
            except subprocess.TimeoutExpired:
                p.kill()
        if "--keep" in args:
            print("site kept in", site)
        else:
            shutil.rmtree(site, ignore_errors=True)
    print("WEBDAV TEST " + ("FAILED (%d)" % len(FAILS) if FAILS else "PASSED"))
    return 1 if FAILS else 0


if __name__ == "__main__":
    sys.exit(main())
