#!/usr/bin/env python3
"""Security regressions, with the REAL sign-in / permission API and the Go web server (set up like entrypoint.sh).

  lockout   a burst of parallel guesses gets no more tries than ten one after the other: the right password hidden in
            the burst is refused (Basic auth, web sign-in, change password, share link password); a burst with only the
            right password still works (rclone, file apps)
  paths     the sign-in check and the web server read the request path / Destination the same way ("#" in the path,
            "://" inside the Destination path)
  root      a user sees only the shares they can open (page + PROPFIND, both PROPFIND paths); an admin sees all
  pages     Content-Security-Policy + X-Frame-Options; folder zips (hard links, empty, uses); API rate limit
  links     the listing tells nothing about the target of a link that leaves its share

  python3 .github/scripts/security_test.py      (binary: ODP_GO_BIN or built from server/)
"""
import concurrent.futures, hashlib, json, os, re, secrets, shutil, sys, tempfile, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import nav_test as N
import webdav_real_test as W

N.SITE_PORT = W.N.SITE_PORT = 18098
check, req, PW, FAILS = W.check, W.req, W.PW, W.FAILS
PW.update({u: u.capitalize() + "-pass-1!" for u in ("dave", "erin", "frank")})
JSON = {"Content-Type": "application/json", "X-WPro-CSRF": "1"}
D1 = {"Depth": "1"}
DISK = {}
LINKS = ""        # the root folder with the share links


def pbkdf2_real(pw):
    """As slow as a real stored password: the time between the lockout check and the result is what is tested."""
    salt = secrets.token_hex(16)
    return "pbkdf2_sha512$600000$%s$%s" % (salt, hashlib.pbkdf2_hmac("sha512", pw.encode(), bytes.fromhex(salt), 600000).hex())


def burst(jobs, last=None):
    """All jobs at once, then (0.3 s later: behind them in the queue, long before they are all checked) last."""
    with concurrent.futures.ThreadPoolExecutor(len(jobs) + 1) as ex:
        fs = [ex.submit(j) for j in jobs]
        if last:
            time.sleep(0.3)
            fs.append(ex.submit(last))
        return [f.result() for f in fs]


def login(user, pw=None):
    return req("POST", "/__wpro_api/login", body=json.dumps({"username": user, "password": pw or PW[user]}), headers=JSON)


def cookie(res):
    return (res[1].getheader("Set-Cookie") or "").split(";")[0]


def wrong(n):
    return ["wrong-%d" % i for i in range(n)]


def part_paths():
    print("Paths: the sign-in check and the server agree")
    base = "http://127.0.0.1:%d" % N.SITE_PORT
    for p in ("/#/../private/secret.txt", "/media/#/../../private/secret.txt", "/media#/../private/secret.txt",
              "/media/%23/../../private/secret.txt", "/media/%3f/../../private/secret.txt", "/%2e/private/secret.txt"):
        st, _, data = req("GET", p, "alice")
        check("alice GET %s refused" % p, st in (400, 403, 404) and b"top secret" not in data, (st, data[:40]))
    st, _, _ = req("PUT", "/media/#/../../private/put.txt", "alice", body=b"x")
    check("alice PUT with # into private refused", st in (400, 403, 404) and not os.path.exists(DISK["private"] + "/put.txt"), st)
    st, _, _ = req("PUT", "/media/src.txt", "alice", body=b"evil")
    check("alice PUT media/src.txt", st in (201, 204), st)
    for share in ("private", "docs"):
        for d in ("/%s/x://h/../../../%s/media/evil.txt" % (share, share), "/%s/x://h/../../media/evil.txt" % share,
                  base + "/media/x://h/../../../%s/evil.txt" % share, base + "/media/#/../../%s/evil.txt" % share,
                  "//h/%s/evil.txt" % share, "/%s/evil.txt?://h/media/evil.txt" % share):
            st, _, _ = req("COPY", "/media/src.txt", "alice", headers={"Destination": d})
            found = [f for f in ("evil.txt", "media/evil.txt", "x:/h/media/evil.txt") if os.path.exists(os.path.join(DISK[share], f))]
            check("alice COPY to %s: nothing written in %s" % (d.replace(base, ""), share), not found, (st, found))
            for f in found:
                os.remove(os.path.join(DISK[share], f))
    for d in ("/media/#/../../x", "/media/.", "/docs/../media", base + "/media?x", "/newfile/#/a"):
        st, _, _ = req("COPY", "/media/src.txt", "admin", headers={"Destination": d})
        check("admin COPY to %s: root lock holds" % d.replace(base, ""), st == 403
              and os.path.islink(LINKS + "/media") and not os.path.lexists(LINKS + "/newfile"), st)
    from urllib.parse import quote
    for n in ("a#b.txt", "a?b.txt", "100%.txt", "%23.txt", "Ảnh ;+&.txt"):
        st, _, _ = req("PUT", "/media/" + quote(n), "alice", body=n.encode())
        st2, _, _ = req("COPY", "/media/" + quote(n), "alice", headers={"Destination": base + "/media/c-" + quote(n)})
        st3, _, data = req("GET", "/media/c-" + quote(n), "alice")
        check("PUT / COPY / GET name %r" % n, st in (201, 204) and st2 in (201, 204) and st3 == 200 and data == n.encode()
              and os.path.exists(os.path.join(DISK["media"], n)), (st, st2, st3))


def part_root():
    print("Root listing")
    def names(user, how):
        if how == "page":
            return set(re.findall(rb'class="link"><a href="([^"/?]+)', req("GET", "/", user)[2]))
        body = b'<?xml version="1.0"?><propfind xmlns="DAV:"><propname/></propfind>' if how == "propname" else None
        st, _, data = req("PROPFIND", "/", user, headers=D1, body=body)
        return set(re.findall(rb"<D:href>/([^/<]+)/?</D:href>", data))
    for how in ("page", "allprop", "propname"):   # propname goes through x/net/webdav, allprop through propfind.go
        got = names("alice", how)
        check("alice, %s: only media + docs" % how, got == {b"media", b"docs"}, got)
        got = names("admin", how)
        check("admin, %s: every share" % how, got == {b"media", b"docs", b"private", b"adminonly"}, got)
    check("alice opens private -> 403", req("GET", "/private/", "alice")[0] == 403)

    print("Links leaving their share")
    m = DISK["media"]
    os.symlink(DISK["private"] + "/big.bin", m + "/leak-file")
    os.symlink(DISK["private"], m + "/leak-dir")
    os.makedirs(m + "/real")
    open(m + "/real/r.bin", "wb").write(b"r" * 2048)
    os.symlink("real/r.bin", m + "/in-file")
    os.symlink(m + "/real", m + "/in-dir")
    page = req("GET", "/media/", "alice")[2].decode()
    row = lambda n: re.search(r'<a href="%s(/?)"[^\n]*?class="size">([^<]*)<[^\n]*?class="date">([^<]*)<' % n, page)
    r = row("leak-file")
    check("link to a file outside: no size / date of the target", bool(r) and "MiB" not in r[2] and "2001" not in r[3], r and r.groups())
    r = row("leak-dir")
    check("link to a folder outside: not shown as a folder", bool(r) and r[1] == "" and "2001" not in r[3], r and r.groups())
    r = row("in-file")
    check("link to a file inside: size of the file", bool(r) and r[2] == "2.0 KiB", r and r.groups())
    r = row("in-dir")
    check("link to a folder inside: still a folder", bool(r) and r[1] == "/", r and r.groups())
    data = req("PROPFIND", "/media/", "alice", headers=D1)[2]
    check("PROPFIND leaves the outside links out", b"leak-" not in data and b"in-file" in data)
    check("opening the outside link -> 403", req("GET", "/media/leak-file", "alice")[0] == 403)


def part_lockout():
    print("Lockout: parallel guesses")
    res = burst([lambda: req("PROPFIND", "/media/", "frank", headers=D1)] * 40)
    check("40 parallel requests with the right password: all 207", all(r[0] == 207 for r in res), sorted({r[0] for r in res}))

    basic = lambda p: req("PROPFIND", "/media/", "carol", p, headers=D1)
    res = burst([lambda p=p: basic(p) for p in wrong(29)], lambda: basic(PW["carol"]))
    check("Basic auth: right password behind 29 parallel guesses refused", res[-1][0] == 401, res[-1][0])
    check("Basic auth: locked after the burst", basic(PW["carol"])[0] == 401)

    res = burst([lambda p=p: login("dave", p) for p in wrong(14)], lambda: login("dave"))
    codes = [r[0] for r in res]
    check("web sign-in: 14 parallel guesses: 10 tried, then 429", codes[:14].count(401) == 10 and codes[:14].count(429) == 4, codes)
    check("web sign-in: right password behind them refused", codes[-1] == 429, codes[-1])

    ck = cookie(login("erin"))
    chpw = lambda p: req("POST", "/__wpro_api/change_password", cookie=ck, headers=JSON, body=json.dumps({"old": p, "new": "Another-pass-9"}))
    res = burst([lambda p=p: chpw(p) for p in wrong(20)])
    check("change password: at most 10 tries in a burst of 20", sum(r[0] == 403 for r in res) == 10, sorted(r[0] for r in res))
    check("change password: locked after the burst", chpw(PW["erin"])[0] == 429)

    ck = cookie(login("admin"))
    st, _, data = req("POST", "/__wpro_api/share", cookie=ck, headers=JSON,
                      body=json.dumps({"path": "/media/src.txt", "password": "Link-pass", "ttl": 3600}))
    url = "/s/" + json.loads(data).get("token", "")
    check("share link made", st == 200 and len(url) > 3, (st, data[:200]))
    form = {"Content-Type": "application/x-www-form-urlencoded"}
    post = lambda p: req("POST", url, headers=form, body="password=" + p)
    time.sleep(4)      # share_limit: 5 r/s, burst 15
    res = burst([lambda p=p: post(p) for p in wrong(14)])
    check("share link password: at most 10 tries in a burst of 14", sum(r[0] == 403 for r in res) == 10, sorted(r[0] for r in res))
    check("share link password: locked after the burst", post("Link-pass")[0] == 429)


def part_headers():
    print("Page headers")
    ck = cookie(login("alice"))
    for name, res in (("folder page", req("GET", "/media/", cookie=ck)), ("sign-in page", req("GET", "/.fancyindex/login.html"))):
        h = res[1]
        csp = h.getheader("Content-Security-Policy") or ""
        check("%s: only the same origin may frame it" % name, res[0] == 200 and "frame-ancestors 'self'" in csp
              and h.getheader("X-Frame-Options") == "SAMEORIGIN", (res[0], csp))
        check("%s: no scripts of other sites" % name, "script-src 'self' 'unsafe-inline'" in csp and "object-src 'none'" in csp, csp)


def part_zip():
    print("Share links of folders")
    m = DISK["media"]
    os.makedirs(m + "/empty")
    os.makedirs(m + "/links")
    open(m + "/links/a.bin", "wb").write(b"z" * 700_000)
    for i in range(3):
        os.link(m + "/links/a.bin", m + "/links/b%d.bin" % i)      # 2.8 MB to zip, 0.7 MB for du; limit in this test: 2 MB
    os.makedirs(m + "/ok")
    open(m + "/ok/f.txt", "w").write("f")
    ck = cookie(login("alice"))
    def link(path):
        data = json.loads(req("POST", "/__wpro_api/share", cookie=ck, headers=JSON, body=json.dumps({"path": path, "ttl": 3600, "max_uses": 1}))[2])
        return data["token"]
    left = lambda: [s["token"] for s in json.loads(req("GET", "/__wpro_api/shares", cookie=ck)[2])["shares"]]
    tok = link("/media/ok")
    check("token has 128 bits", len(tok) == 22, tok)
    st, _, data = req("GET", "/s/" + tok)
    check("folder downloads as a zip, use counted", st == 200 and data[:2] == b"PK" and tok not in left(), (st, data[:60]))
    tok = link("/media/empty")
    st, _, data = req("GET", "/s/" + tok)
    check("empty folder: says so, no use counted", st == 404 and b"nothing" in data and tok in left(), (st, data[:60]))
    st, _, data = req("GET", "/s/" + link("/media/links"))
    check("hard links count in full for the size limit", st == 413, (st, data[:60]))
    st, _, data = req("POST", "/__wpro_api/zip_prepare", cookie=ck, headers=JSON, body=json.dumps({"paths": ["/media/links"]}))
    check("same for a selection", b"too large" in data, (st, data[:80]))


def part_flood():
    print("API rate limit")
    ck = cookie(login("alice"))
    res = burst([lambda: [req("GET", "/__wpro_api/protocols", cookie=ck)[0] for _ in range(8)]] * 16)
    codes = [c for r in res for c in r]
    check("128 requests at once (opening the app many times): all answered", set(codes) == {200}, sorted(set(codes)))
    import socket
    socks = []                                  # more than the burst: refused, not queued without end
    for _ in range(700):
        s = socket.create_connection(("127.0.0.1", N.SITE_PORT), 5)
        s.sendall(b"GET /__wpro_api/protocols HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
        socks.append(s)
    refused = 0
    for s in socks:
        s.settimeout(20)
        refused += b" 429 " in s.recv(200)
        s.close()
    check("700 requests at once: those past the burst refused (429)", refused > 100, refused)


def main():
    global LINKS
    work = tempfile.mkdtemp(prefix="omni-sec-")
    os.chmod(work, 0o755)
    srv = api = None
    try:
        site = os.path.join(work, "site")
        for d in ("fancyindex", "data", "tmp", "www"):
            os.makedirs(os.path.join(site, d))
        shutil.copy(os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "..", "fancyindex", "login.html"), os.path.join(site, "fancyindex"))
        LINKS = www = os.path.join(site, "www")
        for name in ("media", "docs", "private", "adminonly"):
            DISK[name] = os.path.join(work, "disk", name)
            os.makedirs(DISK[name])
            os.symlink(DISK[name], os.path.join(www, name))
        # What the "://" Destination trick would need to exist
        for share in ("docs", "private"):
            os.makedirs(os.path.join(DISK[share], "media"))
        open(DISK["private"] + "/secret.txt", "w").write("top secret")
        with open(DISK["private"] + "/big.bin", "wb") as f:
            f.truncate(5 << 20)
        for p in (DISK["private"] + "/big.bin", DISK["private"]):
            os.utime(p, (1e9, 1e9))      # 2001-09-09
        data, cfg = os.path.join(site, "data"), os.path.join(site, "options.json")
        json.dump({"users": [{"username": u, "role": "admin" if u == "admin" else "user",
                              "password_hash": (W.pbkdf2 if u in ("admin", "alice") else pbkdf2_real)(PW[u])} for u in PW],
                   "shares": [{"name": "media", "path": DISK["media"]},
                              {"name": "docs", "path": DISK["docs"], "read_only": True},
                              {"name": "private", "path": DISK["private"], "allowed_users": ["admin"]},
                              {"name": "adminonly", "path": DISK["adminonly"], "admin_only": True}]}, open(cfg, "w"))
        api, port = W.start_api(work, www, data, cfg, env={"LOCK_ROOT": "true", "RUN_AS_ROOT": "true", "SHARE_ZIP_MAX_MB": "2"})
        srv = N.start_server(site, www, port, lock_root=True, max_upload="0", show_dotfiles=True)
        time.sleep(0.3)
        part_paths()
        part_root()
        part_headers()
        part_zip()
        part_lockout()
        part_flood()
        print("SECURITY TEST FAILED: %d check(s)" % len(FAILS) if FAILS else "SECURITY TEST PASSED")
        return 1 if FAILS else 0
    finally:
        if srv:
            N.stop(srv)
        if api:
            api.terminate()
            api.wait(10)
        shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
