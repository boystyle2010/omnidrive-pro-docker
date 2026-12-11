#!/usr/bin/env python3
"""Go migration, wave 2: the Go API ("omnidrive api") must answer exactly like the Python API.

Starts both APIs on two identical copies of the same data (users, shares, files, an existing sessions.json), sends
both the same requests one after the other and compares status, the headers that matter and the body (JSON with
random values such as tokens, session ids and times replaced; downloads byte by byte, zips by their file list).
At the end the data files both wrote are compared too (options.json byte for byte, shares.json, sessions.json,
audit.jsonl, tokens, Home OS link). Covers every route of the API: sign-in check for the web server, login / logout,
Basic auth + lockout, CSRF, sessions / devices, API tokens + v1 routes, Sign-in from Home OS + backup, Shared
folders, share links (password, zip), zip of a selection, permissions, git status, storage, audit log, terminal,
quick zip, password change, signing key rotation.

  python3 .github/scripts/api_compare_test.py      (Go binary: ODP_GO_BIN, or built from server/; needs zip, git)
"""
import base64, hashlib, hmac, http.client, io, json, os, re, secrets, shutil, struct, subprocess, sys, tempfile, time, zipfile, zlib

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import webdav_real_test as W

PW = {"admin": "Adm1n-pass!", "alice": "Al1ce-pass!", "carol": "C4rol-pass!"}
FAILS = []
CHECKS = [0]


def check(name, ok, detail=""):
    CHECKS[0] += 1
    if not ok:
        print("  FAIL " + name + "  (%s)" % (detail,))
        FAILS.append(name)


def png():
    raw = b"\x00\xff\x00\x00"
    def chunk(t, d):
        return struct.pack(">I", len(d)) + t + d + struct.pack(">I", zlib.crc32(t + d) & 0xffffffff)
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", 1, 1, 8, 2, 0, 0, 0)) + \
        chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b"")


def build(base):
    """One copy of the data: shares on 'disk', one link per share at the root (like entrypoint.sh step 2)."""
    www, data, disk = os.path.join(base, "www"), os.path.join(base, "data"), os.path.join(base, "disk")
    for d in (www, data):
        os.makedirs(d)
    for d in ("media/Phim ảnh", "media/sub", "docs", "private", "backup", "storage", "mnt/usb", "extra"):
        os.makedirs(os.path.join(disk, d))
    files = {"media/a.txt": "alpha", "media/B.txt": "bravo", "media/.hidden": "dot", "media/sub/c.md": "# c",
             "media/Phim ảnh/tên file.txt": "xin chào", "docs/readme.txt": "read me", "private/secret.txt": "top secret",
             "storage/s.txt": "storage", "mnt/usb/u.txt": "usb", "media/app.db": "db", "media/x.log": "log"}
    for rel, text in files.items():
        with open(os.path.join(disk, rel), "w") as f:
            f.write(text)
    with open(os.path.join(disk, "media/pic.png"), "wb") as f:
        f.write(png())
    os.symlink(os.path.join(disk, "private"), os.path.join(disk, "media/esc"))        # into another share
    os.symlink("/etc/no-such-file-odp", os.path.join(disk, "media/out"))             # outside, target missing
    os.symlink("sub/../../private", os.path.join(disk, "media/up"))                  # relative, climbs out
    os.symlink("sub", os.path.join(disk, "media/inside"))                            # stays inside: allowed
    t = 1700000000
    for dp, dns, fns in os.walk(disk):
        for n in dns + fns:
            os.utime(os.path.join(dp, n), (t, t), follow_symlinks=False)
    for name, rel in (("media", "media"), ("docs", "docs"), ("private", "private"), ("backup", "backup"), ("storage", "storage")):
        os.symlink(os.path.join(disk, rel), os.path.join(www, name))
    cfg = os.path.join(base, "options.json")
    users = [{"username": "admin", "password_hash": W.pbkdf2(PW["admin"])},
             {"username": "alice", "role": "user", "password_hash": W.pbkdf2(PW["alice"])},
             {"username": "carol", "role": "User ", "password_hash": W.pbkdf2(PW["carol"]), "note": "Đặng – 😀"},
             {"username": "legacy", "role": "user", "password": "plain-pass1"}]
    json.dump({"users": users, "smb_enabled": False, "show_dotfiles": False,
               "shares": [{"name": "media", "path": os.path.join(disk, "media")},
                          {"name": "docs", "path": os.path.join(disk, "docs"), "read_only": True},
                          {"name": "private", "path": os.path.join(disk, "private"), "allowed_users": ["admin", ""]},
                          {"name": "backup", "path": os.path.join(disk, "backup")},
                          {"name": "storage", "path": os.path.join(disk, "storage")}],
               "extra_setting": {"keep": [1, 2.5, None, True]}}, open(cfg, "w"), indent=2)
    return www, data, cfg, disk


class Side:
    def __init__(self, kind, base):
        self.kind, self.base = kind, base
        self.www, self.data, self.cfg, self.disk = build(base)
        self.jar = {}
        self.vals = {}

    def start(self, work):
        env = {"LOCK_ROOT": "true", "RUN_AS_ROOT": "true", "ENABLE_TERMINAL": "true", "APP_VERSION": "9.9.9",
               "LAN_IP": "192.168.1.5", "SMB_PORT": "445", "PUBLIC_URL": "https://files.example"}
        self.proc, self.port = W.start_api(work, self.www, self.data, self.cfg, env=env, mnt=os.path.join(self.disk, "mnt"),
                                           defaults=(os.path.join(self.disk, "extra"), os.path.join(self.disk, "nothere")),
                                           kind=self.kind)

    def request(self, method, path, headers, body):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=60)
        c.request(method, path, body=body, headers=headers)
        r = c.getresponse()
        data = r.read()
        hdrs = {k.lower(): v for k, v in r.getheaders()}
        c.close()
        return r.status, hdrs, data


VOLATILE = {"token", "sid", "created", "last_seen", "exp", "time", "updated", "code", "id", "last_used", "total", "used", "free"}
STAMP = re.compile(r"\d{8}[_-]\d{6}")


def norm(v, side, key=None):
    if isinstance(v, dict):
        return {k: norm(x, side, k) for k, x in v.items()}
    if isinstance(v, list):
        return [norm(x, side) for x in v]
    if key in VOLATILE and v not in (None, "", 0, False):
        return "<%s>" % type(v).__name__
    if isinstance(v, str):
        v = v.replace(side.base, "<W>")
        v = STAMP.sub("<stamp>", v)
        v = re.sub(r"^device \S{1,6}$", "device <sid>", v)
        for name, val in side.vals.items():
            if val:
                v = v.replace(val, "<" + name + ">")
    return v


def cookie_of(h):
    sc = h.get("set-cookie", "")
    m = re.match(r"wpro_sess=([^;]*)", sc)
    return (m.group(1) if m else None), re.sub(r"wpro_sess=[^;]+", "wpro_sess=<tok>", sc)


def body_view(status, h, data, side):
    ct = h.get("content-type", "")
    if "json" in ct:
        try:
            return norm(json.loads(data.decode()), side)
        except Exception as e:
            return "bad json: %r %s" % (data[:200], e)
    if "zip" in ct:
        return sorted(zipfile.ZipFile(io.BytesIO(data)).namelist())
    return data.replace(side.base.encode(), b"<W>")


def both(sides, name, method, path, headers=None, body=None, sess=None, basic=None, keep=None, ip="10.0.0.1",
         csrf=True, compare_body=True, save=None):
    """Sends one request to both APIs and compares. path / body / headers may be functions of the side."""
    out = []
    for s in sides:
        p = path(s) if callable(path) else path
        b = body(s) if callable(body) else body
        h = dict(headers(s) if callable(headers) else (headers or {}))
        h.setdefault("X-Real-IP", ip)
        if method == "POST" and csrf:
            h.setdefault("X-WPro-CSRF", "1")
        if isinstance(b, (dict, list)):
            b = json.dumps(b)
            h.setdefault("Content-Type", "application/json")
        if sess:
            h["Cookie"] = "wpro_sess=" + s.jar.get(sess, "none")
        if basic:
            h["Authorization"] = "Basic " + base64.b64encode(("%s:%s" % (basic, PW.get(basic, basic))).encode()).decode()
        st, rh, data = s.request(method, p, h, b)
        tok, ck = cookie_of(rh)
        if keep and tok:
            s.jar[keep] = tok
        if save:
            save(s, st, rh, data)
        view = {"status": st, "cookie": ck,
                "location": norm(rh.get("location", ""), s), "disposition": rh.get("content-disposition", ""),
                "type": rh.get("content-type", ""), "cache": rh.get("cache-control", ""), "user": rh.get("x-wpro-user", "")}
        if compare_body:
            view["body"] = body_view(st, rh, data, s)
        out.append(view)
    py, go = out
    for k in py:
        check("%s: %s" % (name, k), py[k] == go[k], "python=%r go=%r" % (py[k], go[k]))
    return out


def ticket(code, nonce=None, iat=None, exp=None, iss="homeos"):
    now = int(time.time())
    p = base64.urlsafe_b64encode(json.dumps({"iss": iss, "user": "x", "iat": iat or now, "exp": exp or now + 60,
                                             "nonce": nonce or secrets.token_hex(8)}).encode()).rstrip(b"=").decode()
    sig = base64.urlsafe_b64encode(hmac.new(code.encode(), ("v1." + p).encode(), hashlib.sha256).digest()).rstrip(b"=").decode()
    return "v1.%s.%s" % (p, sig)


def run(sides):
    B = lambda *a, **k: both(sides, *a, **k)
    print("sign-in check (web server auth_request)")
    B("auth_check: nobody", "GET", "/__wpro_api/auth_check", headers={"X-Original-URI": "/media/a.txt"})
    for user, method, uri, extra in [
            ("admin", "GET", "/media/a.txt", {}), ("alice", "GET", "/private/secret.txt", {}),
            ("admin", "GET", "/private/secret.txt", {}), ("alice", "PUT", "/docs/x.txt", {}),
            ("admin", "PUT", "/docs/x.txt", {}), ("admin", "PUT", "/new.txt", {}), ("admin", "MKCOL", "/", {}),
            ("alice", "PROPFIND", "/", {}), ("alice", "GET", "/media/../private/secret.txt", {}),
            ("alice", "GET", "/media/%2e%2e/private/secret.txt", {}), ("alice", "GET", "/.fancyindex/x.js", {}),
            ("alice", "GET", "/s/abc", {}), ("alice", "GET", "/__wpro_api/sessions", {}), ("alice", "GET", "/nope/x", {}),
            ("alice", "COPY", "/media/a.txt", {"X-Original-Destination": "http://h/docs/a.txt"}),
            ("alice", "MOVE", "/media/a.txt", {"X-Original-Destination": "/media/b.txt"}),
            ("alice", "COPY", "/media/a.txt", {"X-Original-Destination": "https://h:8090/"}),
            ("alice", "COPY", "/media/a.txt", {"X-Original-Destination": "//h/private/x"}),
            ("admin", "MOVE", "/media/a.txt", {"X-Original-Destination": "http://h/media/%C3%A1.txt?x=1"}),
            ("alice", "GET", "/usb/u.txt", {}), ("admin", "GET", "/usb/u.txt", {}), ("legacy", "GET", "/media/", {})]:
        PW.setdefault("legacy", "plain-pass1")
        B("auth_check %s %s %s" % (user, method, uri), "GET", "/__wpro_api/auth_check", basic=user,
          headers=dict({"X-Original-URI": uri, "X-Original-Method": method}, **extra))
    B("auth_check: no method header", "GET", "/__wpro_api/auth_check", basic="alice", headers={"X-Original-URI": "/media/"})
    B("auth_check: bad basic", "GET", "/__wpro_api/auth_check", headers={"Authorization": "Basic !!!", "X-Original-URI": "/media/"})

    print("lockout")
    PW["carol-wrong"] = "nope"
    for i in range(11):
        B("carol wrong #%d" % i, "GET", "/__wpro_api/auth_check", ip="10.0.0.9",
          headers={"Authorization": "Basic " + base64.b64encode(b"carol:nope").decode(), "X-Original-URI": "/media/"})
    B("carol right but locked", "GET", "/__wpro_api/auth_check", basic="carol", ip="10.0.0.9", headers={"X-Original-URI": "/media/"})
    B("carol right other ip", "GET", "/__wpro_api/auth_check", basic="carol", ip="10.0.0.10", headers={"X-Original-URI": "/media/"})

    print("login / CSRF / body")
    B("login without CSRF", "POST", "/__wpro_api/login", body={"username": "admin", "password": PW["admin"]}, csrf=False)
    B("login wrong", "POST", "/__wpro_api/login", body={"username": "admin", "password": "x"}, ip="10.0.0.2")
    B("login unknown", "POST", "/__wpro_api/login", body={"username": "ghost", "password": "x"}, ip="10.0.0.2")
    B("login bad json", "POST", "/__wpro_api/login", body="{nope", headers={"Content-Type": "application/json"})
    B("login json list", "POST", "/__wpro_api/login", body=[1, 2])
    B("login admin", "POST", "/__wpro_api/login", body={"username": " admin ", "password": PW["admin"]}, keep="admin",
      headers={"User-Agent": "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) Safari/605.1"})
    B("login alice short", "POST", "/__wpro_api/login", body={"username": "alice", "password": PW["alice"], "remember": False},
      keep="alice", headers={"User-Agent": "TestAgent/1.0", "X-Forwarded-Proto": "https"})
    B("login legacy", "POST", "/__wpro_api/login", body={"username": "legacy", "password": "plain-pass1"}, keep="legacy")
    B("login carol (new device)", "POST", "/__wpro_api/login", body={"username": "carol", "password": PW["carol"]}, keep="carol",
      headers={"User-Agent": "Other/2.0", "CF-Visitor": '{"scheme":"https"}'}, ip="10.0.0.11")
    B("auth_check by session", "GET", "/__wpro_api/auth_check", sess="alice", headers={"X-Original-URI": "/media/x", "X-Original-Method": "PUT"})
    B("auth_check by old session (from file)", "GET", "/__wpro_api/auth_check", sess="old", headers={"X-Original-URI": "/media/"})
    B("auth_check by forged session", "GET", "/__wpro_api/auth_check", headers={"Cookie": "wpro_sess=abc.def", "X-Original-URI": "/media/"})

    print("protocols / sessions")
    for who in ("admin", "alice"):
        B("protocols " + who, "GET", "/__wpro_api/protocols", sess=who)
        B("sessions " + who, "GET", "/__wpro_api/sessions", sess=who)
    B("protocols nobody", "GET", "/__wpro_api/protocols")
    B("session_ack one", "POST", "/__wpro_api/session_ack", sess="admin", body=lambda s: {"sid": s.jar["carol"].rsplit(".", 1)[0]})
    B("session_ack all", "POST", "/__wpro_api/session_ack", sess="admin", body={"all": True})
    B("sessions after ack", "GET", "/__wpro_api/sessions", sess="admin")

    print("API tokens + v1")
    B("tokens by basic (no session)", "GET", "/__wpro_api/tokens", basic="admin")
    B("tokens alice", "GET", "/__wpro_api/tokens", sess="alice")
    B("token_create alice", "POST", "/__wpro_api/token_create", sess="alice", body={"name": "x"})
    B("token_create", "POST", "/__wpro_api/token_create", sess="admin", body={"name": "  Home OS dashboard  "},
      save=lambda s, st, h, d: s.vals.update(tok=json.loads(d)["token"], tokid=json.loads(d)["item"]["id"]))
    B("tokens", "GET", "/__wpro_api/tokens", sess="admin")
    bearer = lambda s: {"Authorization": "Bearer " + s.vals["tok"]}
    B("v1 info by token", "GET", "/__wpro_api/v1/info", headers=bearer)
    B("v1 info alice", "GET", "/__wpro_api/v1/info", sess="alice")
    B("v1 info bad token", "GET", "/__wpro_api/v1/info", headers={"Authorization": "Bearer odp_nope"})
    for q in ("/", "/media", "/media/", "/media/sub", "/private", "/nope", "/media/a.txt", "/media/Phim%20%E1%BA%A3nh", "/../etc"):
        B("v1 list " + q, "GET", "/__wpro_api/v1/list?path=" + q, headers=bearer)
    B("v1 list alice private", "GET", "/__wpro_api/v1/list?path=/private", sess="alice")
    B("v1 list blank path", "GET", "/__wpro_api/v1/list?path=", headers=bearer)
    B("v1 storage", "GET", "/__wpro_api/v1/storage", headers=bearer)
    B("v1 storage refresh", "GET", "/__wpro_api/v1/storage?refresh=1", headers=bearer)
    B("v1 image", "GET", "/__wpro_api/v1/image?path=/media/pic.png", headers=bearer)
    B("v1 image not picture", "GET", "/__wpro_api/v1/image?path=/media/a.txt", headers=bearer)
    B("v1 image missing", "GET", "/__wpro_api/v1/image?path=/media/no.png", headers=bearer)
    B("v1 unknown", "GET", "/__wpro_api/v1/nope", headers=bearer)
    B("token_delete", "POST", "/__wpro_api/token_delete", sess="admin", body=lambda s: {"id": s.vals["tokid"]})
    B("token_delete again", "POST", "/__wpro_api/token_delete", sess="admin", body=lambda s: {"id": s.vals["tokid"]})
    B("v1 info deleted token", "GET", "/__wpro_api/v1/info", headers=bearer)

    print("Sign-in from Home OS")
    B("homeos_link off", "GET", "/__wpro_api/homeos_link", sess="admin")
    B("homeos_sso link off", "GET", "/__wpro_api/homeos_sso?ticket=v1.a.b&next=/media/")
    B("homeos_link_create", "POST", "/__wpro_api/homeos_link_create", sess="admin",
      save=lambda s, st, h, d: s.vals.update(hos=json.loads(d)["code"]))
    B("homeos_link on", "GET", "/__wpro_api/homeos_link", sess="admin")
    B("homeos_sso good", "GET", lambda s: "/__wpro_api/homeos_sso?next=/media/sub/%3Fx%3D1&ticket=" + ticket(s.vals["hos"], nonce="nonce-0001"),
      keep="hos", headers={"User-Agent": "HomeOS"})
    B("homeos_sso replay", "GET", lambda s: "/__wpro_api/homeos_sso?next=/media/&ticket=" + ticket(s.vals["hos"], nonce="nonce-0001"))
    B("homeos_sso already signed in", "GET", lambda s: "/__wpro_api/homeos_sso?next=/&ticket=" + ticket(s.vals["hos"]), sess="hos")
    B("homeos_sso bad next", "GET", lambda s: "/__wpro_api/homeos_sso?next=//evil.example/&ticket=" + ticket(s.vals["hos"]))
    B("homeos_sso next api", "GET", lambda s: "/__wpro_api/homeos_sso?next=/__wpro_api/x&ticket=" + ticket(s.vals["hos"]))
    B("homeos_sso expired", "GET", lambda s: "/__wpro_api/homeos_sso?ticket=" + ticket(s.vals["hos"], iat=1000, exp=1060))
    B("homeos_sso lives too long", "GET", lambda s: "/__wpro_api/homeos_sso?ticket=" + ticket(s.vals["hos"], exp=int(time.time()) + 300))
    B("homeos_sso from the future", "GET", lambda s: "/__wpro_api/homeos_sso?ticket=" + ticket(s.vals["hos"], iat=int(time.time()) + 100))
    B("homeos_sso short nonce", "GET", lambda s: "/__wpro_api/homeos_sso?ticket=" + ticket(s.vals["hos"], nonce="abc"))
    B("homeos_sso wrong iss", "GET", lambda s: "/__wpro_api/homeos_sso?ticket=" + ticket(s.vals["hos"], iss="x"))
    B("homeos_sso bad sig", "GET", "/__wpro_api/homeos_sso?next=/media/&ticket=" + ticket("hos_wrong"), ip="10.0.0.20")
    B("homeos_backup", "POST", lambda s: "/__wpro_api/v1/homeos_backup?folder=/backup",
      headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"]), "Content-Type": "application/json"}, body='{"a": 1}')
    B("homeos_backup not json", "POST", "/__wpro_api/v1/homeos_backup?folder=/backup",
      headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"])}, body="[1]")
    B("homeos_backup docs (read only)", "POST", "/__wpro_api/v1/homeos_backup?folder=/docs",
      headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"])}, body="{}")
    B("homeos_backup missing folder", "POST", "/__wpro_api/v1/homeos_backup?folder=/media/none",
      headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"])}, body="{}")
    B("homeos_backup empty", "POST", "/__wpro_api/v1/homeos_backup?folder=/backup",
      headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"])})
    B("homeos_backup bad ticket", "POST", "/__wpro_api/v1/homeos_backup", headers={"X-HomeOS-Ticket": "v1.x.y"}, body="{}")
    B("homeos_backup no csrf", "POST", "/__wpro_api/v1/homeos_backup", body="{}", csrf=False)
    B("homeos_link alice", "GET", "/__wpro_api/homeos_link", sess="alice")

    print("Shared folders")
    B("share_folders", "GET", "/__wpro_api/share_folders", sess="admin")
    B("share_folders alice", "GET", "/__wpro_api/share_folders", sess="alice")
    B("share_folders basic", "GET", "/__wpro_api/share_folders", basic="admin")
    B("share_folders docs rw", "POST", "/__wpro_api/share_folders", sess="admin", body={"name": "docs", "read_only": False})
    B("share_folders usb off", "POST", "/__wpro_api/share_folders", sess="admin", body={"name": "usb", "enabled": False})
    B("share_folders extra on ro", "POST", "/__wpro_api/share_folders", sess="admin", body={"name": "extra", "enabled": True, "read_only": True})
    B("share_folders unknown", "POST", "/__wpro_api/share_folders", sess="admin", body={"name": "nope"})
    B("share_folders alice post", "POST", "/__wpro_api/share_folders", sess="alice", body={"name": "docs"})
    B("v1 info after share changes", "GET", "/__wpro_api/v1/info", sess="admin")
    B("auth_check usb off", "GET", "/__wpro_api/auth_check", basic="admin", headers={"X-Original-URI": "/usb/u.txt"})

    print("share links")
    B("share create file", "POST", "/__wpro_api/share", sess="alice", body={"path": "/media/a.txt", "ttl": "120", "max_uses": 2},
      save=lambda s, st, h, d: s.vals.update(sh1=json.loads(d)["token"]))
    B("share create folder pw", "POST", "/__wpro_api/share", sess="admin", body={"path": "/media/sub", "password": "pw1", "ttl": None},
      save=lambda s, st, h, d: s.vals.update(sh2=json.loads(d)["token"]))
    B("share create private by alice", "POST", "/__wpro_api/share", sess="alice", body={"path": "/private/secret.txt"})
    B("share create missing", "POST", "/__wpro_api/share", sess="alice", body={"path": "/media/none"})
    B("share create root", "POST", "/__wpro_api/share", sess="alice", body={"path": "/"})
    B("share create pw too long", "POST", "/__wpro_api/share", sess="alice", body={"path": "/media/a.txt", "password": "x" * 129})
    B("shares alice", "GET", "/__wpro_api/shares", sess="alice")
    B("shares admin", "GET", "/__wpro_api/shares", sess="admin")
    B("share download", "GET", lambda s: "/s/" + s.vals["sh1"])
    B("share download dl route", "GET", lambda s: "/__wpro_api/share_dl?token=" + s.vals["sh1"], sess="alice")
    B("share download used up", "GET", lambda s: "/s/" + s.vals["sh1"])
    B("share pw page", "GET", lambda s: "/s/" + s.vals["sh2"] + "/x")
    form = {"Content-Type": "application/x-www-form-urlencoded"}
    B("share pw wrong", "POST", lambda s: "/s/" + s.vals["sh2"], body="password=nope", headers=form, csrf=False)
    B("share pw right (zip)", "POST", lambda s: "/s/" + s.vals["sh2"], body="password=pw1", headers=form, csrf=False)
    B("share unknown", "GET", "/s/nope")
    B("share revoke by other", "POST", "/__wpro_api/share", sess="carol", body=lambda s: {"action": "revoke", "token": s.vals["sh2"]})
    B("share revoke", "POST", "/__wpro_api/share", sess="admin", body=lambda s: {"action": "revoke", "token": s.vals["sh2"]})
    B("shares after", "GET", "/__wpro_api/shares", sess="admin")

    print("links out of a share")
    for p in ("/media/esc", "/media/esc/secret.txt", "/media/out", "/media/up", "/media/inside", "/media/inside/c.md"):
        B("v1 list " + p, "GET", "/__wpro_api/v1/list?path=" + p, sess="alice")
        B("share create " + p, "POST", "/__wpro_api/share", sess="alice", body={"path": p})
        B("zip_prepare " + p, "POST", "/__wpro_api/zip_prepare", sess="alice", body={"paths": [p]})
        B("perm_info " + p, "GET", "/__wpro_api/perm_info?path=" + p, sess="admin")
        B("exec cwd " + p, "POST", "/__wpro_api/exec", sess="admin", body={"cmd": "pwd", "cwd": p})
        B("git_status " + p, "GET", "/__wpro_api/git_status?path=" + p, sess="alice")
        B("homeos_backup " + p, "POST", "/__wpro_api/v1/homeos_backup?folder=" + p,
          headers=lambda s: {"X-HomeOS-Ticket": ticket(s.vals["hos"])}, body="{}")

    B("homeos_link_off", "POST", "/__wpro_api/homeos_link_off", sess="admin")

    print("zip of a selection")
    for label, paths in (("one file", ["/media/a.txt"]), ("two", ["/media/a.txt", "/media/sub/"]),
                         ("two folders", ["/media/a.txt", "/docs/readme.txt"]), ("none", []), ("private", ["/private/secret.txt"]),
                         ("root", ["/"]), ("unicode", ["/media/Phim ảnh"])):
        B("zip_prepare " + label, "POST", "/__wpro_api/zip_prepare", sess="alice", body={"paths": paths},
          save=lambda s, st, h, d, label=label: s.vals.update({"zip_" + label: json.loads(d).get("token", "")}))
    for label in ("one file", "two", "unicode"):
        B("zip_selected " + label, "GET", lambda s, label=label: "/__wpro_api/zip_selected?token=" + s.vals["zip_" + label], sess="alice")
    B("zip_selected again", "GET", lambda s: "/__wpro_api/zip_selected?token=" + s.vals["zip_two"], sess="alice")

    print("permissions / git / storage")
    B("perm_info alice", "GET", "/__wpro_api/perm_info?path=/media/a.txt", sess="alice")
    B("perm_info", "GET", "/__wpro_api/perm_info?path=/media/a.txt", sess="admin")
    B("perm_info root", "GET", "/__wpro_api/perm_info?path=/", sess="admin")
    B("perm_info link", "GET", "/__wpro_api/perm_info?path=/media", sess="admin")
    B("perm_set bad", "POST", "/__wpro_api/perm_set", sess="admin", body={"path": "/media/a.txt", "mode": "999"})
    B("perm_set", "POST", "/__wpro_api/perm_set", sess="admin", body={"path": "/media/a.txt", "mode": "4751"})
    B("perm_info after", "GET", "/__wpro_api/perm_info?path=/media/a.txt", sess="admin")
    B("perm_set -R files", "POST", "/__wpro_api/perm_set", sess="admin", body={"path": "/media/sub/", "mode": "0640", "recursive": True, "scope": "files"})
    B("perm_set owner", "POST", "/__wpro_api/perm_set", sess="admin", body={"path": "/media/a.txt", "mode": "644", "owner": "0", "group": "root"})
    B("perm_set unknown owner", "POST", "/__wpro_api/perm_set", sess="admin", body={"path": "/media/a.txt", "mode": "644", "owner": "no-such-user"})
    B("git_status", "GET", "/__wpro_api/git_status?path=/media", sess="admin")
    B("git_status nobody", "GET", "/__wpro_api/git_status?path=/media")
    B("disk", "GET", "/__wpro_api/disk", sess="alice")

    print("terminal / quick zip")
    B("exec alice", "POST", "/__wpro_api/exec", sess="alice", body={"cmd": "id"})
    B("exec", "POST", "/__wpro_api/exec", sess="admin", body={"cmd": "echo hi; echo err >&2; pwd; exit 3", "cwd": "/media/sub"})
    B("exec empty", "POST", "/__wpro_api/exec", sess="admin", body={"cmd": "  "})
    B("exec bad cwd", "POST", "/__wpro_api/exec", sess="admin", body={"cmd": "pwd", "cwd": "/media/a.txt"})
    B("exec signal", "POST", "/__wpro_api/exec", sess="admin", body={"cmd": "kill -9 $$"})
    B("snapshot current", "POST", "/__wpro_api/snapshot", sess="admin", body={"target": "current", "cwd": "/media"})
    B("snapshot storage", "POST", "/__wpro_api/snapshot", sess="admin", body={"target": "storage"})
    B("snapshot alice", "POST", "/__wpro_api/snapshot", sess="alice", body={})

    print("audit")
    B("audit alice", "GET", "/__wpro_api/audit", sess="alice")
    B("audit admin", "GET", "/__wpro_api/audit?limit=40", sess="admin")
    B("audit_clear alice", "POST", "/__wpro_api/audit_clear", sess="alice")

    print("password change")
    B("chpw wrong old", "POST", "/__wpro_api/change_password", sess="alice", body={"old": "x", "new": "New-pass-1234"})
    B("chpw short", "POST", "/__wpro_api/change_password", sess="alice", body={"old": PW["alice"], "new": "short"})
    B("chpw same", "POST", "/__wpro_api/change_password", sess="alice", body={"old": PW["alice"], "new": PW["alice"]})
    B("login alice 2nd device", "POST", "/__wpro_api/login", body={"username": "alice", "password": PW["alice"]}, keep="alice2")
    B("chpw ok", "POST", "/__wpro_api/change_password", sess="alice", body={"old": PW["alice"], "new": "New-pass-1234"})
    PW["alice"] = "New-pass-1234"
    B("alice 2nd device signed out", "GET", "/__wpro_api/sessions", sess="alice2")
    B("alice new password", "GET", "/__wpro_api/auth_check", basic="alice", headers={"X-Original-URI": "/media/"})

    print("sessions: revoke / rotate / logout")
    B("revoke unknown", "POST", "/__wpro_api/session_revoke", sess="alice", body={"sid": "nope"})
    B("revoke other user's by alice", "POST", "/__wpro_api/session_revoke", sess="alice", body=lambda s: {"sid": s.jar["carol"].rsplit(".", 1)[0]})
    B("revoke carol by admin", "POST", "/__wpro_api/session_revoke", sess="admin", body=lambda s: {"sid": s.jar["carol"].rsplit(".", 1)[0]})
    B("revoke self", "POST", "/__wpro_api/session_revoke", sess="legacy", body=lambda s: {"sid": s.jar["legacy"].rsplit(".", 1)[0]})
    B("revoke all others (alice)", "POST", "/__wpro_api/session_revoke", sess="alice", body={"all_others": True})
    B("rotate alice", "POST", "/__wpro_api/session_revoke", sess="alice", body={"rotate": True})
    B("sessions admin", "GET", "/__wpro_api/sessions", sess="admin")
    B("logout alice", "POST", "/__wpro_api/logout", sess="alice")
    B("alice signed out", "GET", "/__wpro_api/protocols", sess="alice")
    B("audit after", "GET", "/__wpro_api/audit", sess="admin")
    B("audit_clear", "POST", "/__wpro_api/audit_clear", sess="admin")
    B("audit cleared", "GET", "/__wpro_api/audit?limit=0", sess="admin")
    B("rotate", "POST", "/__wpro_api/session_revoke", sess="admin", body={"rotate": True})
    B("admin signed out", "GET", "/__wpro_api/sessions", sess="admin")

    print("unknown routes / methods")
    B("GET unknown", "GET", "/__wpro_api/nope")
    B("POST unknown", "POST", "/__wpro_api/nope", basic="admin")
    B("POST unknown no auth", "POST", "/__wpro_api/nope")
    B("body too large", "POST", "/__wpro_api/login", body="{" + " " * (1024 * 1024 + 10) + "}")


def compare_files(sides):
    print("data files")
    py, go = sides
    a, b = open(py.cfg, "rb").read(), open(go.cfg, "rb").read()
    hashes = lambda t: re.sub(rb'"(password_hash|crypt_hash)": "[^"]*"', rb'"\1": "<h>"', t.replace(py.base.encode(), b"<W>").replace(go.base.encode(), b"<W>"))
    check("options.json byte for byte (hashes aside)", hashes(a) == hashes(b), "\n%s\n---\n%s" % (a.decode()[:1500], b.decode()[:1500]))
    for name in ("shares.json", "sessions.json", "api_tokens.json", "known_devices.json"):
        pa, pb = os.path.join(py.data, name), os.path.join(go.data, name)
        if not os.path.exists(pa) and not os.path.exists(pb):
            continue
        ja, jb = json.load(open(pa)), json.load(open(pb))
        if isinstance(ja, dict):
            ja, jb = [norm(v, py) for v in ja.values()], [norm(v, go) for v in jb.values()]
        elif name == "api_tokens.json":
            ja, jb = norm(ja, py), norm(jb, go)
            for t in ja + jb:
                t["hash"] = "<h>"
        check(name, ja == jb if name != "known_devices.json" else len(ja) == len(jb), "python=%r go=%r" % (ja, jb))
    la = [json.loads(l) for l in open(os.path.join(py.data, "audit.jsonl"))]
    lb = [json.loads(l) for l in open(os.path.join(go.data, "audit.jsonl"))]
    strip = lambda rows, s: [(r["user"], r["method"], norm(r["path"], s), r["status"], r["ip"], sorted(r)) for r in rows]
    check("audit.jsonl", strip(la, py) == strip(lb, go), "\n%s\n%s" % (strip(la, py), strip(lb, go)))
    check("audit time format", all(re.fullmatch(r"\d{4}-\d\d-\d\d \d\d:\d\d:\d\d", r["time"]) for r in lb), lb[:1])
    for side in sides:
        side.backups = sorted(STAMP.sub("<stamp>", n) for n in os.listdir(os.path.join(side.disk, "backup")))
    check("backup folder", py.backups == go.backups, (py.backups, go.backups))
    for side in sides:
        side.links = sorted((n, os.readlink(os.path.join(side.www, n)).replace(side.base, "<W>")) for n in os.listdir(side.www))
    check("root links (Shared folders)", py.links == go.links, (py.links, go.links))
    m = [oct(os.stat(os.path.join(s.disk, "media/sub/c.md")).st_mode) for s in sides]
    check("perm_set -R result", m[0] == m[1], m)


def main():
    for tool in ("zip", "git"):
        if not shutil.which(tool):
            print("needs " + tool)
            return 1
    work = tempfile.mkdtemp(prefix="omni-apicmp-")
    os.chmod(work, 0o755)
    sides = []
    try:
        sides = [Side("python", os.path.join(work, "py")), Side("go", os.path.join(work, "go"))]
        # An existing session (made by the Python API before the switch) must still work with the Go API
        secret = secrets.token_hex(32)
        sid = "OldSession_ab"
        t = int(time.time())
        for s in sides:
            open(os.path.join(s.data, "session.secret"), "w").write(secret)
            json.dump({sid: {"user": "alice", "created": t - 50, "last_seen": t - 50, "exp": t + 3600, "ip": "10.0.0.7",
                             "last_ip": "10.0.0.7", "ua": "Old", "new": True},
                       "gone": {"user": "alice", "created": 1, "last_seen": 1, "exp": 2, "ip": "", "last_ip": "", "ua": "", "new": False}},
                      open(os.path.join(s.data, "sessions.json"), "w"))
            s.jar["old"] = sid + "." + hmac.new(secret.encode(), sid.encode(), hashlib.sha256).hexdigest()
            s.start(work)
        print("python API port %d, Go API port %d" % (sides[0].port, sides[1].port))
        run(sides)
        compare_files(sides)
        print("%d checks" % CHECKS[0])
        if FAILS:
            print("API COMPARE TEST FAILED: %d check(s)" % len(FAILS))
            return 1
        print("API COMPARE TEST PASSED")
        return 0
    finally:
        for s in sides:
            if getattr(s, "proc", None):
                s.proc.terminate()
                s.proc.wait(10)
        shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
