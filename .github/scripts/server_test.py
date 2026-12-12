#!/usr/bin/env python3
"""Web server (Go, server/) behaviour test.

  server_test.py <vendor_dir>         (binary: ODP_GO_BIN, or built from server/)

1. Folder listings of a tree full of awkward names: byte for byte the same as nginx fancyindex wrote them (the UI
   parses this table). fixtures/fancyindex_listings.json holds nginx's own output for this exact tree (every sort
   order the UI offers, broken links, long / escaped / Vietnamese / emoji names, folder without the final slash),
   recorded while nginx was still in the image; times are UTC.
2. HTTP behaviour: sign-in redirect / Basic challenge, hidden dotfiles, forced download, cache headers, UI files,
   upload into new folders, byte ranges, API refusal, MOVE, upload cut off halfway, PROPFIND of the root.
3. No way out of a share through a symbolic link, WebDAV properties (PROPPATCH) kept across a restart and moved
   with their file, modification time from X-OC-Mtime, Finder's ._name / .DS_Store files.

Needs curl. Exit 0 = pass.
"""
import base64, http.client, json, os, shutil, socket, subprocess, sys, tempfile, threading, time, urllib.parse

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import nav_test as nt  # noqa: E402  (same site and Go binary as the navigation test)

GO_PORT = 18191
FIXTURE = os.path.join(HERE, "fixtures", "fancyindex_listings.json")
os.environ["TZ"] = "UTC"   # listing times in the fixture are UTC
USER, PASSWORD = "admin", "compare-pass"
BASIC = "Basic " + base64.b64encode(("%s:%s" % (USER, PASSWORD)).encode()).decode()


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


def by_size_key(path, page):
    """Sorted by size, folders are ordered by their own size (st_size), which depends on the file system (ext4:
    4096 each, others grow with the entries), so the fixture's folder order is only right where it was recorded.
    Compared instead: every row, the file rows in order, and where the folder rows sit."""
    if "C=S" not in path:
        return None
    rows = page.split(b"\r\n")
    is_dir = [b'class="size">-<' in r for r in rows]
    return [b"<folder>" if d else r for r, d in zip(rows, is_dir)], sorted(r for r, d in zip(rows, is_dir) if d)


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


def go_checks(port, www, procs, go_args):
    A = {"Authorization": BASIC}
    ws = os.path.join(www, "ws")
    os.makedirs(os.path.join(ws, "inside"), exist_ok=True)
    open(os.path.join(ws, "inside", "f.txt"), "w").write("in")
    os.symlink("/etc", os.path.join(ws, "escape"))
    os.symlink(os.path.join(ws, "inside"), os.path.join(ws, "inlink"))
    s, _, _ = req(port, "GET", "/ws/escape/hostname", A)
    check(s == 403, "go: no reading outside the share through a link")
    s, _, _ = req(port, "PUT", "/ws/escape/odp-test", A, b"x")
    check(s == 403 and not os.path.exists("/etc/odp-test"), "go: no writing outside the share through a link")
    s, _, _ = req(port, "COPY", "/ws/page.html", dict(A, Destination="/ws/escape/odp-copy"))
    check(s == 403, "go: no COPY to outside the share through a link")
    s, _, b = req(port, "GET", "/ws/inlink/f.txt", A)
    check(s == 200 and b == b"in", "go: links that stay inside the share still work")
    body = (b'<?xml version="1.0"?><D:propertyupdate xmlns:D="DAV:" xmlns:t="urn:odp-test"><D:set><D:prop>'
            b'<t:color>blue</t:color></D:prop></D:set></D:propertyupdate>')
    s, _, b = req(port, "PROPPATCH", "/ws/page.html", dict(A, **{"Content-Type": "application/xml"}), body)
    check(s == 207 and b"200" in b, "go: PROPPATCH sets a property")
    s, _, _ = req(port, "MOVE", "/ws/page.html", dict(A, Destination="/ws/page-moved.html"))
    check(s in (201, 204), "go: MOVE the file with a property")
    old = procs.pop()
    nt.stop([old])
    procs.append(subprocess.Popen(go_args))
    wait_port(port)
    find = b'<?xml version="1.0"?><D:propfind xmlns:D="DAV:" xmlns:t="urn:odp-test"><D:prop><t:color/></D:prop></D:propfind>'
    s, _, b = req(port, "PROPFIND", "/ws/page-moved.html", dict(A, Depth="0"), find)
    check(s == 207 and b"blue" in b, "go: property kept across a restart and moved with its file")
    s, _, _ = req(port, "DELETE", "/ws/page-moved.html", A)
    s2, _, b = req(port, "PUT", "/ws/page-moved.html", A, b"new")
    s, _, b = req(port, "PROPFIND", "/ws/page-moved.html", dict(A, Depth="0"), find)
    check(b"blue" not in b, "go: property gone with its deleted file")
    s, h, _ = req(port, "PUT", "/ws/mtime.txt", dict(A, **{"X-OC-Mtime": "1600000000"}), b"m")
    check(s in (201, 204) and h.get("x-oc-mtime") == "accepted" and int(os.path.getmtime(os.path.join(ws, "mtime.txt"))) == 1600000000,
          "go: X-OC-Mtime keeps the client's modification time")
    # Finder (owner's choice 2026-12-11): "._name" / ".DS_Store" can be written, are hidden from listings,
    # and follow their file on DELETE / MOVE; other dotfiles stay refused
    s1, _, _ = req(port, "PUT", "/ws/._mtime.txt", A, b"apple")
    s2, _, _ = req(port, "PUT", "/ws/.DS_Store", A, b"ds")
    s3, _, b = req(port, "GET", "/ws/._mtime.txt", A)
    check(s1 in (201, 204) and s2 in (201, 204) and s3 == 200 and b == b"apple", "go: Finder can write ._name and .DS_Store")
    s, _, b = req(port, "PROPFIND", "/ws/._mtime.txt", dict(A, Depth="0"))
    check(s == 207, "go: PROPFIND on Finder's file itself works")
    s, _, b = req(port, "PROPFIND", "/ws/", dict(A, Depth="1"))
    _, _, page = req(port, "GET", "/ws/", A)
    check(s == 207 and b"DS_Store" not in b and b"._mtime" not in b and b"DS_Store" not in page and b"._mtime" not in page,
          "go: Finder's files are hidden from PROPFIND and the web listing")
    s1, _, _ = req(port, "PUT", "/ws/.env", A, b"x")
    s2, _, _ = req(port, "PUT", "/ws/.git/._x", A, b"x")
    check(s1 == 403 and s2 == 403, "go: other dotfiles are still refused")
    s, _, _ = req(port, "MOVE", "/ws/mtime.txt", dict(A, Destination="/ws/renamed.txt"))
    check(s in (201, 204) and os.path.exists(os.path.join(ws, "._renamed.txt")) and not os.path.exists(os.path.join(ws, "._mtime.txt")),
          "go: ._name follows its file on MOVE")
    s, _, _ = req(port, "DELETE", "/ws/renamed.txt", A)
    check(s == 204 and not os.path.exists(os.path.join(ws, "._renamed.txt")), "go: ._name goes with its file on DELETE")
    # PROPFIND of a big folder (Finder / Files app / rclone open it this way): 3000 files
    # 2026-12-11: ~135 ms here (4 folders deep) with x/net/webdav alone, ~60 ms with the per-request caches,
    # ~19 ms with the one-pass Depth 1 answer (propfind.go); nginx took ~10 ms
    big = os.path.join(ws, "deep/er/folder/big")  # cost grew with depth before the caches
    os.makedirs(big)
    for i in range(3000):
        open(os.path.join(big, "file-%04d.txt" % i), "w").write("x")
    times = []
    for _ in range(5):
        t0 = time.time()
        s, _, b = req(port, "PROPFIND", "/ws/deep/er/folder/big/", dict(A, Depth="1"))
        times.append(time.time() - t0)
    n = b.count(b"<D:response>") + b.count(b"<d:response>")
    check(s == 207 and n == 3001, "go: PROPFIND of 3000 files lists them all (%d)" % n)
    check(min(times) < 0.05, "go: PROPFIND of 3000 files is fast (best %.0f ms)" % (min(times) * 1000))


def main():
    args = sys.argv[1:]
    if not args:
        sys.exit(__doc__)
    vendor = os.path.abspath(args[0])
    site = tempfile.mkdtemp(prefix="omni-srv-")
    os.chmod(site, 0o755)
    procs = []
    try:
        www = nt.build_site(vendor, site)
        make_tree(www)
        api = nt.QuietServer(("127.0.0.1", 0), Api)
        threading.Thread(target=api.serve_forever, daemon=True).start()
        api_port = api.server_address[1]
        go_args = [nt.go_binary(site), "-listen", "127.0.0.1:%d" % GO_PORT, "-root", www,
                   "-ui", os.path.join(site, "fancyindex"), "-api", "127.0.0.1:%d" % api_port,
                   "-audit", os.path.join(site, "data", "audit-go.jsonl"), "-access-log=false",
                   "-max-upload", "100m", "-props", os.path.join(site, "data", "props.db")]
        procs.append(subprocess.Popen(go_args))
        check(wait_port(GO_PORT), "go: listening")

        # Folder listings: what nginx fancyindex wrote for the same tree
        fi = os.path.join(site, "fancyindex")
        want = json.load(open(FIXTURE, encoding="utf-8"))
        for path in sorted(want):
            a, b = want[path].encode("utf-8"), listing_mid(GO_PORT, path, fi)
            same = a == b or (b is not None and by_size_key(path, a) == by_size_key(path, b))
            check(same, "listing identical to nginx fancyindex: " + path)
            if not same and b is not None:
                al, bl = a.split(b"\r\n"), b.split(b"\r\n")
                for x, y in zip(al, bl):
                    if x != y:
                        print("     nginx:", x[:300]); print("     go:   ", y[:300]); break
                if len(al) != len(bl):
                    print("     rows: nginx %d go %d" % (len(al), len(bl)))

        print("--- go: HTTP behaviour")
        http_checks("go", GO_PORT, www)
        print("--- go: shares, WebDAV properties, Finder files")
        go_checks(GO_PORT, www, procs, go_args)
    finally:
        nt.stop(procs)
        if "--keep" in args:
            print("site kept in", site)
        else:
            shutil.rmtree(site, ignore_errors=True)
    print("SERVER TEST " + ("FAILED (%d)" % len(FAILS) if FAILS else "PASSED"))
    return 1 if FAILS else 0


if __name__ == "__main__":
    sys.exit(main())
