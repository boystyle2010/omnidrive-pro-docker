#!/usr/bin/env python3
"""FTP data ports: what entrypoint.sh makes of FTP_PASV_MAX_PORT, and that every sample compose file publishes exactly the
ports it sets (a client sent to an unpublished port hangs).

  python3 .github/scripts/ftp_ports_test.py
"""
import os, re, subprocess, sys
import yaml

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
FAILS = []


def check(name, ok, info=""):
    print(("  ok   " if ok else "  FAIL ") + name + ("" if ok else "\n" + str(info)))
    if not ok:
        FAILS.append(name)


def read(name):
    return open(os.path.join(ROOT, name), encoding="utf-8").read()


src = read("entrypoint.sh")
block = re.search(r'^PASV_MAX_PORT=.*?^fi$', src, re.M | re.S).group(0)
conf = re.search(r"cat <<EOF > /etc/vsftpd/vsftpd.conf\n.*?\nEOF$", src, re.M | re.S).group(0).replace("> /etc/vsftpd/vsftpd.conf", "")
for value, want in ((None, "21002"), ("", "21002"), ("21000", "21000"), ("21002", "21002"), ("21009", "21009"),
                    ("21010", "bad"), ("20999", "bad"), ("80", "bad"), ("abc", "bad"), ('"21009"', "bad"), ("21009\nanonymous_enable=YES", "bad")):
    env = {k: v for k, v in os.environ.items() if k != "FTP_PASV_MAX_PORT"}
    if value is not None:
        env["FTP_PASV_MAX_PORT"] = value
    p = subprocess.run(["bash", "-c", 'set -e; ROOT_DIR=/x; log_warn() { echo "WARN $*" >&2; }\n' + block + "\n" + conf], env=env, capture_output=True, text=True)
    got = re.findall(r"^pasv_m\w+_port=(.*)$", p.stdout, re.M)
    check("FTP_PASV_MAX_PORT=%r -> 21000-%s" % (value, "21002 and a warning" if want == "bad" else want), p.returncode == 0
          and got == ["21000", "21002" if want == "bad" else want] and ("WARN" in p.stderr) == (want == "bad")
          and "anonymous_enable=YES" not in p.stdout, (p.stdout, p.stderr))
check("the start log shows the range", "Passive ports: 21000-${PASV_MAX_PORT}" in src)

files = [("docker-compose.yml", read("docker-compose.yml"))]
files += [("README.md compose %d" % (i + 1), t) for i, t in enumerate(t for t in re.findall(r"^```yaml\n(.*?)^```", read("README.md"), re.M | re.S) if re.search(r"^services:", t, re.M))]
check("three sample compose files found", len(files) == 3, [n for n, _ in files])
for name, text in files:
    s = next(iter(yaml.safe_load(text)["services"].values()))
    env = dict(e.split("=", 1) for e in s["environment"])
    pairs = []
    for p in s["ports"]:
        host, cont = (str(p["published"]), str(p["target"])) if isinstance(p, dict) else p.split(":")
        a, b = [list(range(int(x.split("-")[0]), int(x.split("-")[-1]) + 1)) for x in (host, cont)]
        pairs += zip(a, b)
    data = sorted(c for h, c in pairs if 21000 <= c <= 21999 and h == c)
    check(name + ": publishes 21000 to FTP_PASV_MAX_PORT", data == list(range(21000, int(env.get("FTP_PASV_MAX_PORT", 21002)) + 1)) and len(data) == 10, (data, env))

print("FTP PORTS TEST " + ("FAILED: %d check(s)" % len(FAILS) if FAILS else "PASSED"))
sys.exit(1 if FAILS else 0)
