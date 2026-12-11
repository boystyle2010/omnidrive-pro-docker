#!/usr/bin/env python3
"""Navigation test of the OmniDrive file screen on the real web server (Go, server/), as in the image.

  nav_test.py <vendor_dir>

The server binary is ODP_GO_BIN, or built from server/ (needs Go); start_server() is also used by the WebDAV
tests. Needs node + Playwright, and plain nginx (no modules) to play Home Assistant Ingress
(/api/hassio_ingress/<token>/ in front of the same site, like the Supervisor). A small fake API answers the
sign-in check.

Checks open / Back / Forward / two quick taps / create / upload / rename / delete / changes made by another
device / expired session / special names, directly and through Ingress (nav_test.mjs). Exit 0 = pass.
"""
import functools, hashlib, http.server, os, shutil, subprocess, sys, tempfile, threading, time, json

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
HERE = os.path.dirname(os.path.abspath(__file__))
SITE_PORT, INGRESS_PORT = 18090, 18091
COOKIE = "wpro_s=navtest"


class FakeApi(http.server.BaseHTTPRequestHandler):
    """Sign-in check by cookie + empty answers for everything else (git status, info...)."""
    def log_message(self, *a): pass

    def _json(self, code, obj, extra=()):
        body = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        for k, v in extra:
            self.send_header(k, v)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def do_GET(self):
        if self.path.startswith("/__wpro_api/auth_check"):
            ok = COOKIE in (self.headers.get("Cookie") or "")
            return self._json(200 if ok else 401, {}, [("X-Wpro-User", "admin")] if ok else [])
        if self.path.startswith("/__wpro_api/v1/info") or self.path.startswith("/__wpro_api/info"):
            return self._json(200, {"version": "test", "role": "admin", "terminal": True})
        return self._json(200, {})

    do_HEAD = do_GET

    def do_POST(self):
        return self._json(200, {"ok": True})


class QuietServer(http.server.ThreadingHTTPServer):
    def handle_error(self, request, client_address):   # cancelled requests (two quick taps): not an error
        pass


def ingress_conf(site):
    """nginx config for the Home Assistant Ingress stand-in: strips /api/hassio_ingress/tok like the Supervisor
    (whose Ingress is nginx too). The site itself is the Go server."""
    return """pid %s/nginx-ingress.pid;
error_log %s/error.log warn;
events { worker_connections 256; }
http {
    access_log off;
    client_body_temp_path %s/tmp;
    server {
        listen 127.0.0.1:%d;
        client_max_body_size 0;
        location /api/hassio_ingress/tok/ {
            proxy_pass http://127.0.0.1:%d/;
            proxy_set_header Host $host;
            proxy_redirect / /api/hassio_ingress/tok/;
        }
    }
}
""" % (site, site, site, INGRESS_PORT, SITE_PORT)


def go_binary(site):
    """The Go server binary: ODP_GO_BIN, or built from server/ into the test folder."""
    if os.environ.get("ODP_GO_BIN"):
        return os.path.abspath(os.environ["ODP_GO_BIN"])
    out = os.path.join(site, "omnidrive")
    subprocess.run(["go", "build", "-o", out, "./cmd/omnidrive"], cwd=os.path.join(ROOT, "server"), check=True,
                   env=dict(os.environ, CGO_ENABLED="0"))
    return out


def wait_port(port, t=10):
    import socket
    end = time.time() + t
    while time.time() < end:
        try:
            socket.create_connection(("127.0.0.1", port), 0.3).close()
            return True
        except OSError:
            time.sleep(0.05)
    return False


def start_server(site, www, api_port, ingress=False, lock_root=False, show_dotfiles=False, max_upload="100m"):
    """Starts the Go server on SITE_PORT with the arguments entrypoint.sh gives it (+ the Ingress stand-in).
    Returns the processes to stop."""
    procs = []
    args = [go_binary(site), "-listen", "127.0.0.1:%d" % SITE_PORT, "-root", www, "-ui", os.path.join(site, "fancyindex"),
            "-api", "127.0.0.1:%d" % api_port, "-audit", os.path.join(site, "data", "audit.jsonl"), "-access-log=false",
            "-max-upload", max_upload, "-props", os.path.join(site, "data", "props.db")]
    if lock_root:
        args.append("-lock-root")
    if show_dotfiles:
        args.append("-show-dotfiles")
    procs.append(subprocess.Popen(args))
    if ingress:
        conf = os.path.join(site, "nginx-ingress.conf")
        open(conf, "w").write(ingress_conf(site))
        t = subprocess.run(["nginx", "-t", "-c", conf, "-p", site], capture_output=True, text=True)
        if t.returncode:
            stop(procs)
            raise SystemExit(t.stderr)
        procs.append(subprocess.Popen(["nginx", "-c", conf, "-p", site, "-g", "daemon off;"]))
    if not wait_port(SITE_PORT) or (ingress and not wait_port(INGRESS_PORT)):
        stop(procs)
        raise SystemExit("server did not start")
    time.sleep(0.3)
    return procs


def stop(procs):
    for p in procs:
        p.terminate()
        try:
            p.wait(10)
        except subprocess.TimeoutExpired:
            p.kill()


def build_site(vendor, site):
    if not os.path.exists(os.path.join(ROOT, "fancyindex", "tailwind.css")):
        sys.exit("fancyindex/tailwind.css is missing: run  sh tailwind-build.sh  first (Tailwind v4 build)")
    fi = os.path.join(site, "fancyindex")
    shutil.copytree(os.path.join(ROOT, "fancyindex"), fi)
    shutil.copytree(vendor, os.path.join(fi, "vendor"))
    shutil.copy(os.path.join(ROOT, "icon.png"), os.path.join(fi, "icon.png"))
    # Build id exactly like the Dockerfile: hash of every UI file
    h = hashlib.sha256()
    for dp, _dn, fns in sorted(os.walk(fi)):
        for fn in sorted(fns):
            h.update(open(os.path.join(dp, fn), "rb").read())
    bid = h.hexdigest()[:12]
    for n in ("header.html", "footer.html"):
        p = os.path.join(fi, n)
        text = open(p, encoding="utf-8").read().replace("__ODP_BUILD__", bid)
        open(p, "w", encoding="utf-8").write(text)
    for d in ("data", "tmp", "www"):
        os.makedirs(os.path.join(site, d))
    return os.path.join(site, "www")


def main():
    vendor = os.path.abspath(sys.argv[1])
    site = tempfile.mkdtemp(prefix="omni-nav-")
    os.chmod(site, 0o755)
    procs = []
    try:
        www = build_site(vendor, site)
        api = QuietServer(("127.0.0.1", 0), FakeApi)
        threading.Thread(target=api.serve_forever, daemon=True).start()
        procs = start_server(site, www, api.server_address[1], ingress=True)
        env = dict(os.environ, NAV_WWW=www, NAV_COOKIE=COOKIE)
        rc = subprocess.call(["node", os.path.join(HERE, "nav_test.mjs"),
                              "http://127.0.0.1:%d" % SITE_PORT, "http://127.0.0.1:%d/api/hassio_ingress/tok" % INGRESS_PORT], env=env)
        if rc and os.path.exists(os.path.join(site, "error.log")):
            print("--- Ingress stand-in (nginx) error.log (tail)"); print(open(os.path.join(site, "error.log")).read()[-3000:])
        return rc
    finally:
        stop(procs)
        shutil.rmtree(site, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
