#!/usr/bin/env python3
"""Runs the finished image with Docker (own container, own temp folder) and checks what only the real image can show:

  - only an account with the role user: the start is refused, the account stays a user
  - admin + user: both sign in, only the admin gets the admin API; the ten FTP data ports; SMB; stops cleanly

  python3 .github/scripts/image_test.py <image>        (needs docker; smbclient for the SMB part: REQUIRE_SMB=1 makes it a must)
"""
import ftplib, http.client, json, os, shutil, subprocess, sys, tempfile, time

IMAGE, NAME, WEB, FTP, SMB = sys.argv[1], "odp-image-test", 18090, 12121, 10445
PW = {"boss": "Boss-test-2468", "kid": "Kid-test-2468"}
KID, BOSS = ({"username": u, "password": PW[u], "role": r} for u, r in (("kid", "user"), ("boss", "admin")))
FAILS = []


def check(name, ok, info=""):
    print(("  ok   " if ok else "  FAIL ") + name + ("" if ok else "\n" + str(info)[-3000:]), flush=True)
    if not ok:
        FAILS.append(name)


def docker(*a, **k):
    return subprocess.run(["docker", *a], stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True, **k)


def start(users, *opts):
    d = tempfile.mkdtemp()
    json.dump({"users": users, "shares": [{"name": "media", "path": "/media", "read_only": False, "allowed_users": []},
                                          {"name": "omnidrive", "path": "/media", "read_only": False, "allowed_users": []}]}, open(d + "/options.json", "w"))
    r = docker("run", "-d", "--name", NAME, "-v", d + ":/data", *opts, IMAGE)
    if r.returncode:
        sys.exit("docker run: " + r.stdout)
    return d


def state():
    s = json.loads(docker("inspect", "-f", "{{json .State}}", NAME).stdout)
    return s["Running"], s["ExitCode"]


def req(method, path, body=None, cookie=None):
    c = http.client.HTTPConnection("127.0.0.1", WEB, timeout=10)
    h = {"Content-Type": "application/json", "X-WPro-CSRF": "1"}
    if cookie:
        h["Cookie"] = cookie
    c.request(method, path, body, h)
    r = c.getresponse()
    return r.status, r.getheader("Set-Cookie") or "", r.read()


def refused():
    print("Only an account with the role user")
    d = start([KID])
    end = time.time() + 60
    while state()[0] and time.time() < end:
        time.sleep(0.5)
    running, code = state()
    log = docker("logs", NAME).stdout
    check("the container ends by itself with an error", not running and code != 0, (running, code, log))
    check("the log says why and which accounts exist", "No usable account has the role 'admin' (accounts found: kid)" in log, log)
    saved = subprocess.run(["docker", "run", "--rm", "-v", d + ":/data", "--entrypoint", "cat", IMAGE, "/data/options.json"], capture_output=True, text=True).stdout
    check("kid is still a user", [(u["username"], u["role"]) for u in json.loads(saved)["users"]] == [("kid", "user")], saved)


def works():
    print("Admin and user")
    pub = ["-p", "127.0.0.1:%d:8090" % WEB, "-p", "127.0.0.1:%d:2121" % FTP, "-p", "127.0.0.1:%d:445" % SMB, "-p", "127.0.0.1:21000-21009:21000-21009"]
    start([BOSS, KID], *pub, "-e", "FTP_PASV_MAX_PORT=21009", "-e", "FTP_PASV_ADDRESS=127.0.0.1", "-e", "LOCK_ROOT=true")
    docker("exec", NAME, "sh", "-c", "echo inside > /media/in.txt; chmod 644 /media/in.txt")
    ck, end = {}, time.time() + 60
    while time.time() < end and state()[0]:
        try:
            st, c, _ = req("POST", "/__wpro_api/login", json.dumps({"username": "boss", "password": PW["boss"]}))
            if st == 200:
                break
        except OSError:
            pass
        time.sleep(0.5)
    for u in ("boss", "kid"):
        try:
            st, c, data = req("POST", "/__wpro_api/login", json.dumps({"username": u, "password": PW[u]}))
        except OSError as e:
            st, c, data = 0, "", e
        ck[u] = c.split(";")[0]
        check(u + " signs in", st == 200 and ck[u].startswith("wpro_sess="), (st, data, docker("logs", NAME).stdout))
    if FAILS:
        return
    got = {u: req("GET", "/__wpro_api/share_folders", cookie=ck[u])[0] for u in ck}
    check("only boss gets the admin API", got == {"boss": 200, "kid": 403}, got)
    log = docker("logs", NAME).stdout
    check("the share named omnidrive is skipped", any("SHARE NOT SERVED" in l and "omnidrive" in l for l in log.split("\n")), log)
    check("the log shows the ten FTP data ports", "Passive ports: 21000-21009" in log, log)

    ports = set()
    try:
        for _ in range(12):
            f = ftplib.FTP(); f.connect("127.0.0.1", FTP, timeout=15); f.login("boss", PW["boss"])
            s = f.transfercmd("NLST"); ports.add(s.getpeername()[1])
            names = s.makefile().read(); s.close(); f.voidresp(); f.quit()
        check("FTP: boss lists the folder", "media" in names, names)
        check("FTP: data ports above 21002 are used too", ports <= set(range(21000, 21010)) and max(ports) > 21002, ports)
    except (OSError, EOFError, ftplib.Error) as e:
        check("FTP: boss lists the folder", False, (e, ports, docker("logs", NAME).stdout))
    try:
        f = ftplib.FTP(); f.connect("127.0.0.1", FTP, timeout=30); f.login("kid", PW["kid"])
        check("FTP: kid is refused", False)
    except (EOFError, ftplib.Error):
        check("FTP: kid is refused", True)

    if shutil.which("smbclient"):
        def smb(u, share, cmd):
            return subprocess.run(["smbclient", "//127.0.0.1/" + share, "-p", str(SMB), "-U", u + "%" + PW[u], "-c", cmd], capture_output=True, text=True, timeout=30, stdin=subprocess.DEVNULL)
        r = smb("kid", "media", "get in.txt -"); check("SMB: kid reads media", "inside" in r.stdout + r.stderr, r)
        r = smb("kid", "OmniDrive", "ls"); check("SMB: kid cannot open OmniDrive", r.returncode != 0 and "NT_STATUS" in r.stdout + r.stderr, r)
        r = smb("boss", "OmniDrive", "ls"); check("SMB: boss opens OmniDrive", r.returncode == 0 and "media" in r.stdout, r)
    elif os.environ.get("REQUIRE_SMB"):
        check("smbclient installed", False)
    else:
        print("  --   SMB: skipped (no smbclient)")

    t = time.time(); docker("stop", "-t", "30", NAME); t = time.time() - t
    running, code = state()
    check("docker stop: ends by itself in under 10 s (%.1f s, exit code %d)" % (t, code), not running and t < 10 and code != 137, docker("logs", "--tail", "20", NAME).stdout)


for part in (refused, works):
    docker("rm", "-f", NAME)
    try:
        part()
    finally:
        docker("rm", "-f", NAME)
print("IMAGE TEST " + ("FAILED: %d check(s)" % len(FAILS) if FAILS else "PASSED"))
sys.exit(1 if FAILS else 0)
