#!/usr/bin/env python3
"""Settings -> Shared folders: turn folders on / off and read only, with the REAL API and a real server.

Starts the Python API exactly as entrypoint.sh writes it (data paths, /mnt and the default folders moved into a temp
folder) and the web server (nginx, or Go with ODP_BACKEND=go), then changes shares through
GET / POST /__wpro_api/share_folders like the Settings page does and checks what WebDAV clients see:

  read only  -> writes refused (admin too), reads work
  off        -> gone from the root listing, files cannot be opened, nothing deleted
  on again   -> works again; a /mnt mount keeps "Admins only"; a default folder (backup) can be turned on
  refused    -> users that are not admin, Basic auth without a web session, no CSRF header, unknown names

Then runs the smb.conf generator from entrypoint.sh (wpro_smbconf.sh) on the final options.json: shares that are
off are left out, read only -> writable = no, admin only -> valid users = admins; testparm checks the file.

  python3 .github/scripts/share_folders_test.py              (nginx + fancyindex + dav-ext modules)
  ODP_BACKEND=go python3 .github/scripts/share_folders_test.py
"""
import json, os, re, shutil, socket, stat, subprocess, sys, tempfile, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import nav_test as N
import webdav_real_test as W

N.SITE_PORT = W.N.SITE_PORT = 18097
check, req, PW, FAILS = W.check, W.req, W.PW, W.FAILS
JSON = {"Content-Type": "application/json", "X-WPro-CSRF": "1"}


def login(user):
    st, r, data = req("POST", "/__wpro_api/login", body=json.dumps({"username": user, "password": PW[user]}), headers=JSON)
    return (r.getheader("Set-Cookie") or "").split(";")[0]


def folders(ck):
    st, _, data = req("GET", "/__wpro_api/share_folders", cookie=ck)
    return st, ({f["name"]: f for f in json.loads(data)["folders"]} if st == 200 else {})


def set_share(ck, name, enabled=True, read_only=False, headers=JSON, user=None):
    st, _, data = req("POST", "/__wpro_api/share_folders", user=user, cookie=ck, headers=headers,
                      body=json.dumps({"name": name, "enabled": enabled, "read_only": read_only}))
    return st, data


def root_names(user="admin"):
    st, _, data = req("PROPFIND", "/", user, headers={"Depth": "1"})
    return st, set(re.findall(r"<D:href>/([^/<]+)/?</D:href>", data.decode(), flags=re.I))


def run(work, disk, cfg):
    adm, ali = login("admin"), login("alice")
    check("admin and alice signed in", adm.startswith("wpro_sess=") and ali.startswith("wpro_sess="), (adm, ali))

    print("List")
    st, f = folders(adm)
    check("admin GET share_folders -> 200", st == 200, st)
    check("media listed, on, read & write", f.get("media", {}).get("enabled") is True and f["media"]["read_only"] is False, f.get("media"))
    check("docs listed, read only", f.get("docs", {}).get("read_only") is True, f.get("docs"))
    check("/mnt/usb listed, on, admins only", f.get("usb", {}).get("enabled") is True and f["usb"]["admin_only"] is True, f.get("usb"))
    check("default folder backup listed, off", f.get("backup", {}).get("enabled") is False, f.get("backup"))
    check("folders that do not exist are not offered", "storage" not in f, sorted(f))
    st, _ = folders(ali)
    check("alice (user) GET -> 403", st == 403, st)
    st, _, _ = req("GET", "/__wpro_api/share_folders", "admin")
    check("admin with Basic auth only (no web session) GET -> refused", st in (401, 403), st)

    print("Refused changes")
    check("alice POST -> 403", set_share(ali, "media", False)[0] == 403)
    check("admin Basic auth POST -> 403", set_share(None, "media", False, user="admin")[0] == 403)
    check("POST without CSRF header -> 403", set_share(adm, "media", False, headers={"Content-Type": "application/json"})[0] == 403)
    for bad in ("nothere", "../media", "", "host_system"):
        check("unknown name %r -> 400" % bad, set_share(adm, bad, False)[0] == 400)
    st, _, _ = req("PUT", "/media/still.txt", "alice", body=b"x")
    check("media still writable after refused changes", st in (201, 204), st)

    print("Read only")
    st, data = set_share(adm, "media", True, True)
    check("media -> read only", st == 200 and json.loads(data)["ok"], (st, data[:120]))
    st, _, _ = req("PUT", "/media/ro.txt", "alice", body=b"x")
    check("alice PUT in media -> 403", st == 403, st)
    st, _, _ = req("PUT", "/media/ro.txt", "admin", body=b"x")
    check("admin PUT in media -> 403", st == 403, st)
    st, _, _ = req("DELETE", "/media/still.txt", "admin")
    check("admin DELETE in media -> 403", st == 403, st)
    st, _, data = req("GET", "/media/still.txt", "alice")
    check("alice still reads media", st == 200 and data == b"x", st)
    st, _, _ = req("PUT", "/media/ro.txt", cookie=ali, body=b"x")
    check("web session PUT in media -> 403", st == 403, st)
    set_share(adm, "media", True, False)
    st, _, _ = req("PUT", "/media/rw.txt", "alice", body=b"rw")
    check("media back to read & write: alice PUT", st in (201, 204), st)

    print("Off")
    st, data = set_share(adm, "media", False)
    check("media -> off", st == 200, (st, data[:120]))
    st, names = root_names()
    check("media gone from the root listing", st == 207 and "media" not in names and "docs" in names, (st, names))
    check("root link removed", not os.path.lexists(os.path.join(work, "www", "media")))
    for m in ("GET", "PUT"):
        st, _, _ = req(m, "/media/rw.txt", "admin", body=b"y" if m == "PUT" else None)
        check("admin %s in media -> refused" % m, st in (403, 404, 409), st)
    st, _, _ = req("PROPFIND", "/media/", "alice", headers={"Depth": "1"})
    check("alice PROPFIND media -> refused", st in (403, 404), st)
    check("files of media kept on disk", open(os.path.join(disk, "media", "rw.txt"), "rb").read() == b"rw")
    st, f = folders(adm)
    check("media still listed in Settings, off", f.get("media", {}).get("enabled") is False, f.get("media"))
    st, _ = set_share(adm, "media", True, False)
    st, _, data = req("GET", "/media/rw.txt", "alice")
    check("media on again: alice reads the old file", st == 200 and data == b"rw", st)
    st, names = root_names()
    check("media back in the root listing", "media" in names, names)

    print("/mnt mount and default folder")
    set_share(adm, "usb", False)
    st, names = root_names()
    check("usb off: gone from the root", "usb" not in names, names)
    st, _, _ = req("GET", "/usb/u.txt", "admin")
    check("usb off: admin GET refused", st in (403, 404), st)
    set_share(adm, "usb", True, False)
    st, _, data = req("GET", "/usb/u.txt", "admin")
    check("usb on again: admin reads", st == 200 and data == b"usb", st)
    st, _, _ = req("GET", "/usb/u.txt", "alice")
    check("usb on again: still admins only (alice 403)", st == 403, st)
    st, f = folders(adm)
    check("usb keeps Admins only", f.get("usb", {}).get("admin_only") is True, f.get("usb"))
    st, _ = set_share(adm, "backup", True, False)
    check("backup turned on", st == 200, st)
    st, _, _ = req("PUT", "/backup/b.txt", "alice", body=b"b")
    check("backup on: alice writes", st in (201, 204), st)
    check("backup file on disk", open(os.path.join(disk, "backup", "b.txt"), "rb").read() == b"b")
    set_share(adm, "docs", False)

    print("options.json")
    c = json.load(open(cfg))
    check("users kept", [u["username"] for u in c["users"]] == ["admin", "alice", "carol"], c.get("users"))
    sh = {s["name"]: s for s in c["shares"]}
    check("media saved without 'enabled' (on is the default)", "enabled" not in sh["media"] and sh["media"]["read_only"] is False, sh["media"])
    check("docs saved enabled: false", sh["docs"].get("enabled") is False, sh["docs"])
    check("usb saved admin_only", sh["usb"].get("admin_only") is True, sh["usb"])
    check("backup saved with its path", sh["backup"]["path"] == os.path.join(disk, "backup"), sh["backup"])
    check("options.json mode 600", stat.S_IMODE(os.stat(cfg).st_mode) == 0o600, oct(os.stat(cfg).st_mode))
    st, _, data = req("GET", "/__wpro_api/audit", cookie=adm)
    check("change written to the log", b"SHARE_SET" in data or st != 200, st)
    return c


def smbconf(work, cfg, disk):
    print("smb.conf generator (wpro_smbconf.sh from entrypoint.sh)")
    body = W.entry_block("        cat <<'SMBCONF'", "SMBCONF")
    etc, wp = os.path.join(work, "etc"), os.path.join(work, "wpro")
    os.makedirs(etc); os.makedirs(wp)
    open(os.path.join(wp, "admin_users.txt"), "w").write("admin\n")
    open(os.path.join(wp, "all_users.txt"), "w").write("admin alice carol\n")
    body = body.replace("/etc/samba/", etc + "/").replace("/data/wpro/", wp + "/").replace("/mnt/*", os.path.join(disk, "mnt") + "/*")
    head = "#!/bin/bash\nRUN_USER=root\nRUN_GROUP=root\nROOT_DIR=%s\nCONFIG_PATH=%s\nROOT_WRITABLE=no\nSMB_LOG_LEVEL=1\nSMB_APPLE=''\n" % (
        os.path.join(work, "www"), cfg)
    sh = os.path.join(work, "smbconf.sh")
    open(sh, "w").write(head + body + "\n")
    r = subprocess.run(["bash", sh], capture_output=True, text=True)
    check("generator runs", r.returncode == 0, r.stderr[-300:])
    conf = open(os.path.join(etc, "smb.conf")).read()
    sec = {}
    for name, txt in re.findall(r"^\[([^\]]+)\]\n((?:   .*\n?)*)", conf, flags=re.M):
        sec[name] = txt
    check("[OmniDrive] read only (root locked)", "writable = no" in sec.get("OmniDrive", ""), sec.get("OmniDrive"))
    check("[media] read & write, everyone", "writable = yes" in sec.get("media", "") and "valid users = admin alice carol" in sec.get("media", ""), sec.get("media"))
    check("[docs] left out (off)", "docs" not in sec, sorted(sec))
    check("[usb] admins only", "valid users = admin\n" in sec.get("usb", "") + "\n", sec.get("usb"))
    check("[backup] added, everyone", "valid users = admin alice carol" in sec.get("backup", ""), sec.get("backup"))
    check("usb only once (config share, not a second /mnt share)", conf.count("[usb]") == 1, conf.count("[usb]"))
    c = json.load(open(cfg))
    for s in c["shares"]:
        if s["name"] == "media":
            s["read_only"] = True
        if s["name"] == "usb":
            s["enabled"] = False
    json.dump(c, open(cfg, "w"))
    subprocess.run(["bash", sh], capture_output=True)
    conf = open(os.path.join(etc, "smb.conf")).read()
    check("[media] read only -> writable = no", re.search(r"\[media\]\n(?:   .*\n)*?   writable = no", conf) is not None)
    check("/mnt/usb off: no [usb] share at all", "[usb]" not in conf, conf)
    if shutil.which("testparm"):
        r = subprocess.run(["testparm", "-s", "--suppress-prompt", os.path.join(etc, "smb.conf")], capture_output=True, text=True)
        check("testparm accepts smb.conf", r.returncode == 0 and "[media]" in r.stdout, r.stderr[-300:])


def main():
    work = tempfile.mkdtemp(prefix="omni-shares-")
    os.chmod(work, 0o755)
    srv = api = None
    try:
        site = os.path.join(work, "site")
        for d in ("fancyindex", "data", "tmp"):
            os.makedirs(os.path.join(site, d))
        www = os.path.join(work, "www")
        os.makedirs(www)
        disk = os.path.join(work, "disk")
        for d in ("media", "docs", "backup", "mnt/usb"):
            os.makedirs(os.path.join(disk, d))
        open(os.path.join(disk, "docs", "readme.txt"), "w").write("read me")
        open(os.path.join(disk, "mnt", "usb", "u.txt"), "w").write("usb")
        for name, path in (("media", "media"), ("docs", "docs"), ("usb", "mnt/usb")):
            os.symlink(os.path.join(disk, path), os.path.join(www, name))     # like entrypoint.sh step 2
        cfg = os.path.join(site, "options.json")
        json.dump({"users": [{"username": u, "role": "admin" if u == "admin" else "user", "password_hash": W.pbkdf2(PW[u])} for u in ("admin", "alice", "carol")],
                   "shares": [{"name": "media", "path": os.path.join(disk, "media")},
                              {"name": "docs", "path": os.path.join(disk, "docs"), "read_only": True}]}, open(cfg, "w"))
        code = W.entry_block("cat << 'PYEOF' > /usr/local/bin/wpro_api.py", "PYEOF")
        for const, val in (("ROOT_DIR", www), ("DATA_DIR", os.path.join(site, "data")), ("CONFIG_PATH", cfg), ("MNT_DIR", os.path.join(disk, "mnt"))):
            code, n = re.subn(r'^%s = "[^"]*"$' % const, '%s = %r' % (const, val), code, count=1, flags=re.M)
            assert n == 1, const
        code, n = re.subn(r"^SHARE_DEFAULT_DIRS = \(.*\)$", "SHARE_DEFAULT_DIRS = %r" % ((os.path.join(disk, "storage"), os.path.join(disk, "backup")),), code, count=1, flags=re.M)
        assert n == 1, "SHARE_DEFAULT_DIRS"
        code = code.replace('"/usr/local/bin/wpro_smbconf.sh"', repr(os.path.join(work, "no-smbconf.sh")))
        api_py = os.path.join(work, "wpro_api.py")
        open(api_py, "w").write(code)
        api_port = W.free_port()
        api = subprocess.Popen([sys.executable, api_py, str(api_port)], env=dict(os.environ, LOCK_ROOT="true", RUN_AS_ROOT="true"))
        lock_rules = W.entry_block("    ROOT_LOCK_RULES=$(cat <<'LOCKEOF'", "LOCKEOF")
        print("server:", N.BACKEND)
        srv = N.start_server(site, www, api_port, ROOT_LOCK_RULES=lock_rules, MAX_UPLOAD="0", DOTFILES_RULE="")
        for _ in range(50):
            try:
                socket.create_connection(("127.0.0.1", api_port), 0.2).close()
                break
            except OSError:
                time.sleep(0.1)
        time.sleep(0.5)
        run(work, disk, cfg)
        smbconf(work, cfg, disk)
        if FAILS:
            print("SHARE FOLDERS TEST FAILED: %d check(s)" % len(FAILS))
            return 1
        print("SHARE FOLDERS TEST PASSED")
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
