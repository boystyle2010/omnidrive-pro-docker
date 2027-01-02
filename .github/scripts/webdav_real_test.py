#!/usr/bin/env python3
"""WebDAV end-to-end test with the REAL sign-in / permission API and a real sync client (rclone).

Starts the API ("omnidrive api", its data paths in a temp folder) and the Go web server set up like entrypoint.sh
does (root lock on, no upload size limit), with users and shares in options.json:

  admin  (admin)   alice (user)   carol (user, used for the wrong-password lockout)
  media  read / write, everyone        docs  read only        private  only admin

Part 1 (API): sign-in by Basic auth and by web session, wrong passwords, lockout after 10 failures, read-only share,
private share, root lock, COPY / MOVE into a share without write access, COPY / MOVE onto the
source itself, path tricks (../, %2e%2e).
Part 2 (rclone): copy a folder tree (Vietnamese names, spaces, 200 small files, an empty file, a 120 MB file) and
compare every byte, then sync after changes (edit, add, delete, rename), server-side move, purge; alice may not
write to docs.

  python3 .github/scripts/webdav_real_test.py      (needs rclone; the binary is ODP_GO_BIN or built from server/)
"""
import base64, hashlib, http.client, json, os, re, secrets, shutil, socket, subprocess, sys, tempfile, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import nav_test as N

N.SITE_PORT = 18096                      # own port: can run next to the other tests
ROOT = N.ROOT
PW = {"admin": "Adm1n-pass!", "alice": "Al1ce-pass!", "carol": "C4rol-pass!"}
FAILS = []


def check(name, ok, detail=""):
    print(("  ok   " if ok else "  FAIL ") + name + ("" if ok else "  (%s)" % (detail,)))
    if not ok:
        FAILS.append(name)


def pbkdf2(pw):
    # Same format as "omnidrive users" writes; few iterations so the test is fast (the check code path is the same)
    salt = secrets.token_hex(16)
    return "pbkdf2_sha512$%d$%s$%s" % (1000, salt, hashlib.pbkdf2_hmac("sha512", pw.encode(), bytes.fromhex(salt), 1000).hex())


def free_port():
    with socket.socket() as so:
        so.bind(("127.0.0.1", 0))
        return so.getsockname()[1]


def start_api(work, www, data, cfg, env=None, mnt=None, defaults=None, smbconf=None):
    """Starts the API ("omnidrive api", same binary as the web server) on a free port, with its data in the temp
    folder and the paths entrypoint.sh would give it moved there too. Returns (process, port)."""
    port = free_port()
    env = dict(os.environ, **(env or {}))
    args = [N.go_binary(work), "api", "-listen", "127.0.0.1:%d" % port, "-root", www, "-data", data, "-config", cfg,
            "-mnt", mnt or os.path.join(work, "no-mnt"), "-host-root", os.path.join(work, "no-host-root"),
            "-default-dirs", ",".join(defaults or ()), "-smbconf", smbconf or os.path.join(work, "no-smbconf.sh")]
    proc = subprocess.Popen(args, env=env)
    for _ in range(100):
        try:
            socket.create_connection(("127.0.0.1", port), 0.2).close()
            break
        except OSError:
            if proc.poll() is not None:
                raise RuntimeError("the API did not start")
            time.sleep(0.05)
    return proc, port


def req(method, path, user=None, pw=None, body=None, headers=None, cookie=None):
    h = dict(headers or {})
    if user:
        h["Authorization"] = "Basic " + base64.b64encode(("%s:%s" % (user, pw if pw is not None else PW[user])).encode()).decode()
    if cookie:
        h["Cookie"] = cookie
    c = http.client.HTTPConnection("127.0.0.1", N.SITE_PORT, timeout=30)
    c.request(method, path, body=body, headers=h)
    r = c.getresponse()
    data = r.read()
    c.close()
    return r.status, r, data


def part_api():
    print("API: sign-in")
    st, r, _ = req("PROPFIND", "/media/", headers={"Depth": "1"})
    check("no password -> 401 + Basic challenge", st == 401 and "Basic" in (r.getheader("WWW-Authenticate") or ""), st)
    st, r, _ = req("GET", "/media/", headers={"Accept": "text/html"})
    check("browser without session -> sign-in page", st == 302 and "login.html" in (r.getheader("Location") or ""), st)
    st, _, _ = req("PROPFIND", "/media/", "alice", "wrong", headers={"Depth": "1"})
    check("wrong password -> 401", st == 401, st)
    st, _, _ = req("PROPFIND", "/media/", "nobody", "x", headers={"Depth": "1"})
    check("unknown user -> 401", st == 401, st)
    st, _, _ = req("PROPFIND", "/media/", "alice", headers={"Depth": "1"})
    check("right password -> 207", st == 207, st)
    st, r, data = req("POST", "/__wpro_api/login", body=json.dumps({"username": "alice", "password": PW["alice"]}),
                      headers={"Content-Type": "application/json", "X-WPro-CSRF": "1"})
    ck = (r.getheader("Set-Cookie") or "").split(";")[0]
    check("web sign-in -> session cookie", st == 200 and ck.startswith("wpro_sess="), (st, data[:80]))
    st, _, _ = req("PUT", "/media/from-session.txt", body=b"s", cookie=ck)
    check("web session can write to media", st in (201, 204), st)

    print("API: lockout after repeated wrong passwords")
    for _ in range(10):
        req("PROPFIND", "/media/", "carol", "wrong", headers={"Depth": "0"})
    st, _, _ = req("PROPFIND", "/media/", "carol", headers={"Depth": "0"})
    check("carol locked after 10 wrong passwords (right password refused)", st == 401, st)
    st, _, _ = req("POST", "/__wpro_api/login", body=json.dumps({"username": "carol", "password": PW["carol"]}),
                   headers={"Content-Type": "application/json", "X-WPro-CSRF": "1"})
    check("carol locked for web sign-in too", st == 429, st)
    st, _, _ = req("PROPFIND", "/media/", "alice", headers={"Depth": "0"})
    check("other users not locked", st == 207, st)

    print("API: shares and permissions")
    st, _, _ = req("PUT", "/media/a.txt", "alice", body=b"hello")
    check("alice writes to media", st in (201, 204), st)
    st, _, data = req("GET", "/media/a.txt", "alice")
    check("alice reads it back", st == 200 and data == b"hello", st)
    st, _, _ = req("GET", "/docs/readme.txt", "alice")
    check("alice reads docs (read only share)", st == 200, st)
    for m, extra in (("PUT", {}), ("DELETE", {}), ("MKCOL", {})):
        p = "/docs/new/" if m == "MKCOL" else ("/docs/readme.txt" if m == "DELETE" else "/docs/x.txt")
        st, _, _ = req(m, p, "alice", body=b"x" if m == "PUT" else None, headers=extra)
        check("alice %s in docs -> 403" % m, st == 403, st)
    st, _, _ = req("PUT", "/docs/x.txt", "admin", body=b"x")
    check("admin PUT in docs -> 403 (read only is for everyone)", st == 403, st)
    st, _, _ = req("GET", "/private/secret.txt", "alice")
    check("alice reads private -> 403", st == 403, st)
    st, _, _ = req("PROPFIND", "/private/", "alice", headers={"Depth": "1"})
    check("alice lists private -> 403", st == 403, st)
    st, _, data = req("GET", "/private/secret.txt", "admin")
    check("admin reads private", st == 200 and data == b"top secret", st)
    dest = "http://127.0.0.1:%d" % N.SITE_PORT
    st, _, _ = req("COPY", "/media/a.txt", "alice", headers={"Destination": dest + "/docs/a.txt"})
    check("alice COPY media -> docs -> 403", st == 403, st)
    st, _, _ = req("MOVE", "/media/a.txt", "alice", headers={"Destination": dest + "/private/a.txt"})
    check("alice MOVE media -> private -> 403", st == 403, st)
    st, _, _ = req("COPY", "/private/secret.txt", "alice", headers={"Destination": dest + "/media/stolen.txt"})
    check("alice COPY private -> media -> 403", st == 403, st)
    prop = b'<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><mark xmlns="urn:x">alice-was-here</mark></D:prop></D:set></D:propertyupdate>'
    for who, p, want in (("alice", "/docs/readme.txt", 403), ("alice", "/docs/", 403), ("admin", "/docs/readme.txt", 403), ("admin", "/", 403),
                         ("alice", "/private/secret.txt", 403), ("alice", "/media/a.txt", 207), ("alice", "/media/", 207)):
        st, _, _ = req("PROPPATCH", p, who, body=prop)
        check("%s PROPPATCH %s -> %d" % (who, p, want), st == want, st)
    st, _, data = req("PROPFIND", "/docs/readme.txt", "alice", headers={"Depth": "0"})
    check("nothing was noted on the read only file", st == 207 and b"alice-was-here" not in data, st)
    st, _, _ = req("COPY", "/docs/readme.txt", "alice", headers={"Destination": dest + "/media/from-docs.txt"})
    check("alice COPY docs (read only) -> media", st == 201 and req("GET", "/media/from-docs.txt", "alice")[2] == req("GET", "/docs/readme.txt", "alice")[2], st)
    st, _, _ = req("MOVE", "/docs/readme.txt", "alice", headers={"Destination": dest + "/media/moved.txt"})
    check("alice MOVE docs (read only) -> media -> 403", st == 403 and req("GET", "/docs/readme.txt", "alice")[0] == 200, st)
    st, _, _ = req("COPY", "/", "admin", headers={"Destination": dest + "/media/all/"})
    check("COPY of the root -> 403", st == 403, st)

    print("API: conditional writes")
    tag = req("GET", "/media/a.txt", "alice")[1].getheader("ETag")
    st, r, _ = req("PUT", "/media/a.txt", "admin", body=b"admin's", headers={"If-Match": tag})
    check("If-Match, unchanged file: written", st == 201, st)
    st, _, _ = req("PUT", "/media/a.txt", "alice", body=b"alice's old copy", headers={"If-Match": tag})
    check("If-Match, changed file -> 412, kept", st == 412 and req("GET", "/media/a.txt", "alice")[2] == b"admin's", st)
    st, _, _ = req("PUT", "/media/a.txt", "alice", body=b"new", headers={"If-None-Match": "*"})
    check("If-None-Match: * on a file that exists -> 412", st == 412, st)
    st, _, _ = req("PUT", "/media/a.txt", "alice", body=b"hello", headers={"If-Match": r.getheader("ETag")})
    check("If-Match with the ETag of the last PUT: written", st == 201, st)

    st, _, _ = req("COPY", "/media/a.txt", "alice", headers={"Destination": dest + "/media/b.txt"})
    check("alice COPY inside media", st in (201, 204), st)

    print("COPY / MOVE onto, over or into the source: refused, nothing lost")
    for p in ("/media/cm/", "/media/cm/sub/"):
        req("MKCOL", p, "alice")
    req("PUT", "/media/cm/keep.txt", "alice", body=b"keep")
    req("PUT", "/media/cm/sub/in.txt", "alice", body=b"inside")
    for m, src, dst in (("COPY", "/media/cm/sub/", "/media/cm/"), ("MOVE", "/media/cm/sub/", "/media/cm/"),
                        ("MOVE", "/media/cm/", "/media/cm"), ("COPY", "/media/cm", "/media/cm/"),
                        ("COPY", "/media/cm/", "/media/cm/sub/new/"), ("MOVE", "/media/cm/", "/media/cm/sub/new/")):
        st, _, _ = req(m, src, "alice", headers={"Destination": dest + dst, "Overwrite": "T"})
        got = [req("GET", p, "alice")[2] for p in ("/media/cm/keep.txt", "/media/cm/sub/in.txt")]
        check("%s %s -> %s: 403, files still there" % (m, src, dst), st == 403 and got == [b"keep", b"inside"], (st, got))

    print("API: locks of two users")
    info = b'<D:lockinfo xmlns:D="DAV:"><D:lockscope><D:exclusive/></D:lockscope><D:locktype><D:write/></D:locktype><D:owner>o</D:owner></D:lockinfo>'

    def lock(path, user, depth="0", body=info, **h):
        st, r, data = req("LOCK", path, user, body=body, headers={"Depth": depth, **h})
        return st, (r.getheader("Lock-Token") or "").strip("<>"), data

    req("MKCOL", "/media/lk/", "alice")
    req("PUT", "/media/lk/f.txt", "alice", body=b"mine")
    st, tok, data = lock("/media/lk/f.txt", "alice", Timeout="Infinite")
    check("LOCK, Timeout Infinite: 10 minutes, a random token", st == 200 and b"Second-600<" in data and len(tok) > 40, (st, tok))
    _, other, _ = lock("/media/lk2.txt", "admin")
    codes = [req("PUT", "/media/lk/f.txt", "admin", body=b"stolen", headers=h)[0] for h in ({}, {"If": "(<%s>)" % other}, {"If": "(<%d>)" % time.time()})]
    check("another user cannot write under it", codes == [423, 412, 412], codes)
    st, _, _ = req("DELETE", "/media/lk/", "admin")
    check("nor delete the folder", st == 423, st)
    st, _, data = lock("/media/lk/f.txt", "alice", body=None, If="(<%s>)" % tok, Timeout="Second-99999")
    check("refresh: 1 hour at most", st == 200 and b"Second-3600<" in data, (st, data))
    st, _, _ = req("PUT", "/media/lk/f.txt", "alice", body=b"new", headers={"If": "(<%s>)" % tok})
    check("the owner writes with the token", st in (201, 204) and req("GET", "/media/lk/f.txt", "alice")[2] == b"new", st)
    st, _, _ = lock("/media/lk/big.txt", "alice", body=info.replace(b">o<", b">" + b"o" * 200000 + b"<"))
    check("LOCK with a huge owner -> 413", st == 413, st)
    st, _, _ = req("DELETE", "/media/lk/", "alice", headers={"If": "<http://127.0.0.1:%d/media/lk/f.txt> (<%s>)" % (N.SITE_PORT, tok)})
    again = req("MKCOL", "/media/lk/", "admin")[0], req("PUT", "/media/lk/f.txt", "admin", body=b"x")[0]
    check("deleted with the token: the names are free again", st == 204 and again == (201, 201), (st, again))
    req("DELETE", "/media/lk/", "admin")
    req("DELETE", "/media/lk2.txt", "admin", headers={"If": "(<%s>)" % other})

    print("API: pipes and huge PROPFIND")
    os.mkfifo(os.path.join(SHARES["media"], "pipe"), 0o666)
    t0 = time.time()
    codes = [req(m, "/media/pipe", "alice")[0] for m in ("GET", "HEAD")]
    check("GET / HEAD of a named pipe -> 403 at once", codes == [403, 403] and time.time() - t0 < 5, codes)
    os.remove(os.path.join(SHARES["media"], "pipe"))
    ask = b'<D:propfind xmlns:D="DAV:"><D:prop>' + b"<D:supportedlock/>" * 3000 + b"</D:prop></D:propfind>"
    st, _, data = req("PROPFIND", "/media/", "alice", body=ask, headers={"Depth": "1"})
    check("PROPFIND for 3000 properties -> 413", st == 413, (st, len(data)))

    print("API: root lock and path tricks")
    for m, p in (("MKCOL", "/newshare/"), ("PUT", "/root.txt"), ("DELETE", "/media/"), ("DELETE", "/media")):
        st, _, _ = req(m, p, "admin", body=b"x" if m == "PUT" else None)
        check("admin %s %s at root -> 403" % (m, p), st == 403, st)
    st, _, _ = req("MOVE", "/media/b.txt", "admin", headers={"Destination": dest + "/b.txt"})
    check("admin MOVE to root -> 403", st == 403, st)
    for p in ("/media/../private/secret.txt", "/media/%2e%2e/private/secret.txt", "/media/..%2fprivate/secret.txt",
              "/docs/%2e%2e/private/secret.txt"):
        st, _, data = req("GET", p, "alice")
        check("alice GET %s refused" % p, st in (400, 403, 404) and b"top secret" not in data, st)
    st, _, _ = req("PUT", "/media/%2e%2e/docs/evil.txt", "alice", body=b"x")
    check("alice PUT through %2e%2e into docs refused", st in (400, 403, 404) and not os.path.exists(os.path.join(SHARES["docs"], "evil.txt")), st)


def rclone(*args, user="admin", check_rc=True):
    # The server keeps modification times sent as X-OC-Mtime (ownCloud style), so rclone is told it is that kind of server
    env = dict(os.environ, RCLONE_CONFIG_OD_TYPE="webdav", RCLONE_CONFIG_OD_VENDOR="owncloud",
               RCLONE_CONFIG_OD_URL="http://127.0.0.1:%d/" % N.SITE_PORT, RCLONE_CONFIG_OD_USER=user,
               RCLONE_CONFIG_OD_PASS=subprocess.run(["rclone", "obscure", PW[user]], capture_output=True, text=True).stdout.strip())
    p = subprocess.run(["rclone", "--config", "/dev/null", "--retries", "1", "--low-level-retries", "2"] + list(args),
                       capture_output=True, text=True, errors="replace", env=env, timeout=600)
    if check_rc and p.returncode:
        print(p.stdout[-1500:] + p.stderr[-1500:])
    return p


def tree_sha(d):
    out = {}
    for dp, _dn, fns in os.walk(d):
        for fn in fns:
            fp = os.path.join(dp, fn)
            out[os.path.relpath(fp, d)] = hashlib.sha256(open(fp, "rb").read()).hexdigest()
    return out


def part_rclone(work):
    print("rclone: copy, check, sync, move, purge")
    src = os.path.join(work, "src")
    names = ["Ảnh gia đình/ảnh 1.jpg", "Ảnh gia đình/Tết 2026/bánh chưng.png", "My Documents/report final (v2).txt",
             "My Documents/a+b=c & d#e.txt", "empty.txt", "ít dấu/ghi chú.md"]
    for i, n in enumerate(names):
        os.makedirs(os.path.dirname(os.path.join(src, n)) or src, exist_ok=True)
        open(os.path.join(src, n), "wb").write(os.urandom(i * 3000))
    for i in range(200):
        os.makedirs(os.path.join(src, "many"), exist_ok=True)
        open(os.path.join(src, "many", "photo_%03d.jpg" % i), "wb").write(os.urandom(1000 + i))
    with open(os.path.join(src, "big.bin"), "wb") as f:
        for _ in range(120):
            f.write(os.urandom(1 << 20))
    t0 = time.time()
    p = rclone("copy", src, "od:media/sync", "--transfers", "8", "--checkers", "8")
    check("rclone copy (206 files, 120 MB) in %.1f s" % (time.time() - t0), p.returncode == 0, p.returncode)
    on_disk = os.path.join(SHARES["media"], "sync")
    check("server files byte-identical to the source", tree_sha(on_disk) == tree_sha(src),
          "%d vs %d files" % (len(tree_sha(on_disk)), len(tree_sha(src))))
    p = rclone("check", src, "od:media/sync", "--download")
    check("rclone check --download: no differences", p.returncode == 0, p.stderr[-300:])
    p = rclone("lsf", "-R", "od:media/sync/Ảnh gia đình")
    check("rclone lists Vietnamese folder names", "Tết 2026/bánh chưng.png" in p.stdout, p.stdout[:200])

    # changes: edit (other size), add, delete, rename
    open(os.path.join(src, "My Documents", "report final (v2).txt"), "wb").write(b"edited, now longer" * 1000)
    open(os.path.join(src, "ít dấu", "mới.txt"), "wb").write(b"new file")
    os.remove(os.path.join(src, "many", "photo_007.jpg"))
    os.rename(os.path.join(src, "empty.txt"), os.path.join(src, "empty renamed.txt"))
    p = rclone("sync", src, "od:media/sync", "--transfers", "8")
    check("rclone sync after edit / add / delete / rename", p.returncode == 0, p.returncode)
    check("server matches the source after sync", tree_sha(on_disk) == tree_sha(src), "")
    # Modification times are kept on the server, so rclone sync also uploads an edit that keeps the size
    same = os.path.join(src, "ít dấu", "ghi chú.md")
    old = open(same, "rb").read()
    open(same, "wb").write(bytes(255 - b for b in old))
    rclone("sync", src, "od:media/sync")
    synced = open(os.path.join(on_disk, "ít dấu", "ghi chú.md"), "rb").read() != old
    check("rclone sync uploads a same-size edit (modification times kept)", synced)
    p = rclone("sync", src, "od:media/sync", "--ignore-times")
    check("rclone sync --ignore-times uploads the same-size edit", p.returncode == 0 and tree_sha(on_disk) == tree_sha(src), p.returncode)
    p = rclone("moveto", "od:media/sync/big.bin", "od:media/sync/many/big moved.bin")
    check("rclone server-side move", p.returncode == 0 and os.path.exists(os.path.join(on_disk, "many", "big moved.bin"))
          and not os.path.exists(os.path.join(on_disk, "big.bin")), p.returncode)
    p = rclone("copy", src, "od:docs/sync", user="alice", check_rc=False)
    check("alice rclone copy into docs fails", p.returncode != 0 and not os.path.exists(os.path.join(SHARES["docs"], "sync", "empty renamed.txt")), p.returncode)
    p = rclone("lsf", "od:private", user="alice", check_rc=False)
    check("alice rclone list private fails", p.returncode != 0, p.returncode)
    p = rclone("purge", "od:media/sync")
    check("rclone purge", p.returncode == 0 and not os.path.exists(on_disk), p.returncode)


SHARES = {}


def main():
    if not shutil.which("rclone"):
        sys.exit("rclone not found (apt-get install rclone)")
    work = tempfile.mkdtemp(prefix="omni-real-")
    os.chmod(work, 0o755)
    srv = api = None
    try:
        site = os.path.join(work, "site")
        for d in ("fancyindex", "data", "tmp", "www"):
            os.makedirs(os.path.join(site, d))
        www = os.path.join(site, "www")
        for name in ("media", "docs", "private"):
            SHARES[name] = os.path.join(work, "disk", name)
            os.makedirs(SHARES[name])
            os.symlink(SHARES[name], os.path.join(www, name))     # like entrypoint.sh step 2
        open(os.path.join(SHARES["docs"], "readme.txt"), "w").write("read me")
        open(os.path.join(SHARES["private"], "secret.txt"), "w").write("top secret")
        data = os.path.join(site, "data")
        cfg = os.path.join(site, "options.json")
        json.dump({"users": [{"username": "admin", "role": "admin", "password_hash": pbkdf2(PW["admin"])},
                             {"username": "alice", "role": "user", "password_hash": pbkdf2(PW["alice"])},
                             {"username": "carol", "role": "user", "password_hash": pbkdf2(PW["carol"])}],
                   "shares": [{"name": "media", "path": SHARES["media"]},
                              {"name": "docs", "path": SHARES["docs"], "read_only": True},
                              {"name": "private", "path": SHARES["private"], "allowed_users": ["admin"]}]},
                  open(cfg, "w"))
        api, api_port = start_api(work, www, data, cfg, env={"LOCK_ROOT": "true", "RUN_AS_ROOT": "true"})
        srv = N.start_server(site, www, api_port, lock_root=True, max_upload="0", show_dotfiles=True)
        time.sleep(0.3)
        part_api()
        part_rclone(work)
        if FAILS:
            print("WEBDAV REAL TEST FAILED: %d check(s)" % len(FAILS))
            return 1
        print("WEBDAV REAL TEST PASSED")
        return 0
    finally:
        if srv:
            N.stop(srv)
        if api:
            api.terminate()
            api.wait(10)
        shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
