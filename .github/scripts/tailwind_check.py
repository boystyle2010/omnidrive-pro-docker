#!/usr/bin/env python3
"""Tailwind collision check: no class name the hand-written CSS / JS already uses may also be a Tailwind utility.

  tailwind_check.py            (run after tailwind-build.sh; uses the tailwindcss it installed: TW_DIR or the default)

Every class in a selector of odp-base / odp-ui / odp-page.css, in a class="..." / className / classList call of the
UI files, is offered to Tailwind. A name that makes a utility would restyle elements that use it for something else
(".container" = the page). Known ones are listed in tailwind.input.css (@source not inline(...)); a new one fails here.
Exit 0 = no new collision.
"""
import glob, os, re, subprocess, sys, tempfile

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
FI = os.path.join(ROOT, "fancyindex")
VER = re.search(r"^ARG TAILWIND_VERSION=(\S+)", open(os.path.join(ROOT, "Dockerfile")).read(), re.M).group(1)
TW = os.environ.get("TW_DIR") or os.path.join(os.environ.get("TMPDIR", "/tmp"), "odp-tailwind-" + VER)


def legacy_names():
    names = set()
    for f in ("odp-base.css", "odp-ui.css", "odp-page.css"):
        t = re.sub(r"/\*.*?\*/", "", open(os.path.join(FI, f), encoding="utf-8").read(), flags=re.S)
        t = re.sub(r"url\([^)]*\)", "", t)
        names |= set(re.findall(r"\.([A-Za-z_][A-Za-z0-9_-]*)", t))
    for f in glob.glob(os.path.join(FI, "*.html")) + glob.glob(os.path.join(FI, "*.js")) + glob.glob(os.path.join(FI, "js", "*.js")):
        t = open(f, encoding="utf-8").read()
        names |= set(re.findall(r"classList\.(?:add|remove|toggle|contains)\('([^']+)'", t))
        names |= set(re.findall(r"\.className\s*=\s*'([A-Za-z][\w-]*)'", t))
    return sorted(n for n in names if re.match(r"^[A-Za-z][\w-]*$", n))


def main():
    allowed = set()
    m = re.search(r'@source not inline\("([^"]*)"\)', open(os.path.join(FI, "tailwind.input.css")).read())
    if m:
        allowed = set(m.group(1).split())
    names = [n for n in legacy_names() if n not in allowed]
    d = tempfile.mkdtemp(prefix="odp-twcheck-")
    open(os.path.join(d, "names.txt"), "w").write("\n".join(names))
    open(os.path.join(d, "in.css"), "w").write('@import "tailwindcss/theme.css" layer(theme);\n'
                                              '@import "tailwindcss/utilities.css" layer(utilities) source(none);\n'
                                              '@source "./names.txt";\n')
    env = dict(os.environ, NODE_PATH=os.path.join(TW, "node_modules"))
    subprocess.run([os.path.join(TW, "node_modules", ".bin", "tailwindcss"), "-i", "in.css", "-o", "out.css"],
                   cwd=d, env=env, check=True, capture_output=True)
    out = open(os.path.join(d, "out.css")).read()
    i = out.find("@layer utilities")
    hits = sorted(set(re.findall(r"^\s*\.([A-Za-z0-9_-]+)\s*\{", out[i:], re.M))) if i >= 0 else []
    print("Tailwind check: %d legacy class names, %d known collisions (%s)" % (len(names), len(allowed), " ".join(sorted(allowed))))
    if hits:
        print("FAIL: these class names are also Tailwind utilities: %s\n  -> rename them, or add them to "
              "@source not inline(...) in fancyindex/tailwind.input.css" % " ".join(hits))
        return 1
    print("TAILWIND CHECK PASSED")
    return 0


if __name__ == "__main__":
    sys.exit(main())
