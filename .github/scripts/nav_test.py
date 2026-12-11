#!/usr/bin/env python3
"""Navigation test of the OmniDrive file screen on a REAL nginx (fancyindex + WebDAV), as in the image.

  nav_test.py <vendor_dir>
  ODP_BACKEND=go nav_test.py <vendor_dir>     # the Go server (server/, Go migration) serves the site instead

ODP_BACKEND=nginx (default) | go picks the server, for this test and the WebDAV tests that import start_server()
from here. With go, the binary is ODP_GO_BIN or built from server/ (needs Go); nginx then only plays Ingress.

Needs nginx with the fancyindex and dav-ext modules (Debian/Ubuntu: nginx libnginx-mod-http-fancyindex
libnginx-mod-http-dav-ext), node + Playwright. The nginx configuration is the one entrypoint.sh writes (same
heredoc, test values for the variables); a small fake API answers the sign-in check. A second nginx server
plays Home Assistant Ingress (/api/hassio_ingress/<token>/ in front of the same site).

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


def nginx_conf(site, www_root, api_port, ingress, **over):
    """over: entrypoint.sh variables to set differently (e.g. ROOT_LOCK_RULES, MAX_UPLOAD)."""
    mods = next((d for d in ("/usr/lib/nginx/modules", "/usr/lib64/nginx/modules", "/etc/nginx/modules")
                 if os.path.exists(os.path.join(d, "ngx_http_fancyindex_module.so"))), None)
    if not mods:
        sys.exit("nginx fancyindex module not found (apt-get install libnginx-mod-http-fancyindex libnginx-mod-http-dav-ext)")
    src = open(os.path.join(ROOT, "entrypoint.sh"), encoding="utf-8").read().split("\n")
    start = next(i for i, l in enumerate(src) if l.startswith('cat <<EOF > "$NGINX_CONF"'))
    end = next(i for i in range(start + 1, len(src)) if src[i] == "EOF")
    body = "\n".join(src[start + 1:end])
    env = dict(os.environ,
               RUN_USER="root", RUN_GROUP="root", LOG_LEVEL="warn", WPRO_DATA=os.path.join(site, "data"),
               MAX_UPLOAD="100m", LISTEN_DIRECTIVE="listen 127.0.0.1:%d;" % SITE_PORT, SSL_DIRECTIVES="",
               REAL_IP_CONF="", API_PORT=str(api_port), ROOT_DIR=www_root,
               DOTFILES_RULE="location ~ /\\. { deny all; }",
               INDEX_CONFIG='fancyindex on; fancyindex_exact_size off; fancyindex_localtime on; '
                            'fancyindex_header "/.fancyindex/header.html"; fancyindex_footer "/.fancyindex/footer.html"; '
                            'fancyindex_ignore "fancyindex";',
               ROOT_LOCK_RULES="")
    env.update(over)
    conf = subprocess.run(["bash", "-c", 'eval "cat <<EOF\n$BODY\nEOF"'], env=dict(env, BODY=body),
                          capture_output=True, text=True, check=True).stdout
    fi = os.path.join(site, "fancyindex")
    lines = []
    for l in conf.split("\n"):
        if l.startswith("load_module") and "fancyindex" in l:
            l = "load_module %s/ngx_http_fancyindex_module.so;" % mods
        elif l.startswith("load_module") and "dav_ext" in l:
            l = "load_module %s/ngx_http_dav_ext_module.so;" % mods
        elif l.startswith("user "):
            l = "user root root;" if os.geteuid() == 0 else ""
        elif l.startswith("pid "):
            l = "pid %s/nginx.pid;" % site
        elif l.startswith("error_log "):
            l = "error_log %s/error.log warn;" % site
        l = l.replace("/usr/share/nginx/fancyindex", fi).replace("/var/lib/nginx/tmp/client_body", os.path.join(site, "tmp"))
        l = l.replace("access_log /dev/stdout;", "access_log off;")
        lines.append(l)
    conf = "\n".join(lines)
    # Home Assistant Ingress stand-in: strips /api/hassio_ingress/tok like the Supervisor does
    ingress_srv = """
    server {
        listen 127.0.0.1:%d;
        location /api/hassio_ingress/tok/ {
            proxy_pass http://127.0.0.1:%d/;
            proxy_set_header Host $host;
            proxy_set_header Cookie $http_cookie;
            proxy_pass_request_headers on;
            proxy_redirect / /api/hassio_ingress/tok/;
        }
    }
}""" % (INGRESS_PORT, SITE_PORT)
    conf = conf.rstrip()
    assert conf.endswith("}")
    return conf[:-1] + ingress_srv if ingress else conf


def ingress_only_conf(site):
    """nginx config with only the Ingress stand-in (the site itself is served by the Go server)."""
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


BACKEND = os.environ.get("ODP_BACKEND", "nginx").lower()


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


def start_server(site, www, api_port, ingress=False, **over):
    """Starts the site on SITE_PORT with the ODP_BACKEND server, configured like entrypoint.sh (over: entrypoint
    variables set differently, as for nginx_conf). Returns the processes to stop."""
    procs = []
    conf = os.path.join(site, "nginx.conf")
    if BACKEND == "go":
        args = [go_binary(site), "-listen", "127.0.0.1:%d" % SITE_PORT, "-root", www, "-ui", os.path.join(site, "fancyindex"),
                "-api", "127.0.0.1:%d" % api_port, "-audit", os.path.join(site, "data", "audit.jsonl"), "-access-log=false",
                "-max-upload", over.get("MAX_UPLOAD", "100m")]
        if over.get("ROOT_LOCK_RULES"):
            args.append("-lock-root")
        if over.get("DOTFILES_RULE", "x") == "":
            args.append("-show-dotfiles")
        props = os.path.join(site, "data", "props.db")
        args += ["-props", props]
        procs.append(subprocess.Popen(args))
        if ingress:
            open(conf, "w").write(ingress_only_conf(site))
    else:
        open(conf, "w").write(nginx_conf(site, www, api_port, ingress=ingress, **over))
    if BACKEND != "go" or ingress:
        t = subprocess.run(["nginx", "-t", "-c", conf, "-p", site], capture_output=True, text=True)
        if t.returncode:
            for p in procs:
                p.terminate()
            raise SystemExit(t.stderr)
        procs.append(subprocess.Popen(["nginx", "-c", conf, "-p", site, "-g", "daemon off;"]))
    if not wait_port(SITE_PORT) or (ingress and not wait_port(INGRESS_PORT)):
        raise SystemExit("server did not start (%s)" % BACKEND)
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
        print("server:", BACKEND)
        procs = start_server(site, www, api.server_address[1], ingress=True)
        env = dict(os.environ, NAV_WWW=www, NAV_COOKIE=COOKIE)
        rc = subprocess.call(["node", os.path.join(HERE, "nav_test.mjs"),
                              "http://127.0.0.1:%d" % SITE_PORT, "http://127.0.0.1:%d/api/hassio_ingress/tok" % INGRESS_PORT], env=env)
        if rc and os.path.exists(os.path.join(site, "error.log")):
            print("--- nginx error.log (tail)"); print(open(os.path.join(site, "error.log")).read()[-3000:])
        return rc
    finally:
        stop(procs)
        shutil.rmtree(site, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
