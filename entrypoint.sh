#!/usr/bin/env bash
set -e

log_info()  { echo -e "\033[1;34m[INFO]\033[0m  $(date '+%Y-%m-%d %H:%M:%S') - $*"; }
log_warn()  { echo -e "\033[1;33m[WARN]\033[0m  $(date '+%Y-%m-%d %H:%M:%S') - $*"; }
log_error() { echo -e "\033[1;31m[ERROR]\033[0m $(date '+%Y-%m-%d %H:%M:%S') - $*" >&2; }
exit_nok()  { log_error "$*"; exit 1; }

is_true() {
    case "${1,,}" in
        true|1|yes|on) return 0 ;;
        *) return 1 ;;
    esac
}

APP_VERSION="${APP_VERSION:-1.0.30}"
log_info "--------------------------------------------------------"
log_info " Initializing OmniDrive Pro v${APP_VERSION} (Standalone Docker)"
log_info "--------------------------------------------------------"

CONFIG_PATH="/data/options.json"
UI_DIR="/usr/share/omnidrive/ui"
ROOT_DIR="/var/webdav_root"
WEBDAV_PORT="${WEBDAV_PORT:-8090}"
API_PORT=8098
WPRO_DATA="/data/wpro"

mkdir -p "$WPRO_DATA" /backup /storage /media /share /ssl /mnt
touch "$WPRO_DATA/audit.jsonl"
[ ! -f "$WPRO_DATA/shares.json" ] && echo "{}" > "$WPRO_DATA/shares.json"

# Theo dõi PID các dịch vụ nền để dừng êm khi Docker stop/restart container
SMBD_PID=""
SSHD_PID=""
VSFTPD_PID=""
API_PID=""
WEB_PID=""

cleanup() {
    log_info "Shutting down OmniDrive Pro services gracefully..."
    [ -n "${WEB_PID}" ]    && kill -TERM "${WEB_PID}" 2>/dev/null || true
    [ -n "${API_PID}" ]    && kill -TERM "${API_PID}" 2>/dev/null || true
    [ -n "${SMBD_PID}" ]   && kill -TERM "${SMBD_PID}" 2>/dev/null || true
    [ -n "${SSHD_PID}" ]   && kill -TERM "${SSHD_PID}" 2>/dev/null || true
    [ -n "${VSFTPD_PID}" ] && kill -TERM "${VSFTPD_PID}" 2>/dev/null || true
    wait 2>/dev/null || true
    exit 0
}
trap cleanup SIGTERM SIGINT

# Chạy một dịch vụ nền và tự khởi động lại nếu nó bị dừng/crash (HEALTHCHECK của Docker chỉ kiểm tra tiến trình, không tự khởi động lại).
# Cách dùng: supervise "<tên>" <quiet:0|1> lệnh [tham số...]   -> PID của vòng giám sát nằm trong $SUPERVISE_PID
# quiet=1: output của dịch vụ không đưa ra log thường xuyên mà ghi vào một file tạm; khi dịch vụ dừng, vài dòng cuối
# (ví dụ "500 OOPS: ..." của vsftpd) được in kèm cảnh báo để biết lý do. Cùng một lỗi chỉ in lại khi nội dung thay đổi.
supervise() {
    local name="$1" quiet="$2"; shift 2
    (
        child=""
        out="/tmp/omnidrive-svc-$(printf '%s' "$name" | tr -c 'A-Za-z0-9' '_').log"
        last_err=""
        trap '[ -n "$child" ] && kill -TERM "$child" 2>/dev/null; wait 2>/dev/null; exit 0' TERM INT
        delay=2
        while true; do
            started=$(date +%s)
            # quiet: stdin/stdout/stderr đều là file log (mở đọc-ghi). vsftpd ghi lỗi "500 OOPS" vào fd 0 (kênh điều khiển
            # FTP) chứ không phải stderr, nên nếu fd 0 là /dev/null thì lý do dừng bị mất.
            if [ "$quiet" = "1" ]; then : > "$out"; "$@" 0<>"$out" 1>&0 2>&0 & else "$@" </dev/null & fi
            child=$!
            rc=0; wait "$child" || rc=$?
            child=""
            # Crash ngay sau khi khởi động -> tăng dần thời gian chờ (tối đa 60s) để không spam log
            if [ $(( $(date +%s) - started )) -lt 30 ]; then delay=$(( delay * 2 )); [ "$delay" -gt 60 ] && delay=60; else delay=2; fi
            err=""
            [ "$quiet" = "1" ] && [ -s "$out" ] && err=$(tail -n 5 "$out" | tr -d '\r')
            if [ -n "$err" ] && [ "$err" != "$last_err" ]; then
                log_warn "${name} stopped (exit code ${rc}); restarting in ${delay}s. Last output:"
                printf '%s\n' "$err" | sed 's/^/          | /'
                last_err="$err"
            else
                log_warn "${name} stopped (exit code ${rc}); restarting in ${delay}s..."
            fi
            sleep "$delay" & wait $!
        done
    ) &
    SUPERVISE_PID=$!
}

# Tự động tạo /data/options.json nếu chưa tồn tại, hoặc đồng bộ biến môi trường mỗi lần khởi động
if [ ! -f "$CONFIG_PATH" ]; then
    log_info "Generating default configuration at ${CONFIG_PATH}..."
    cat <<EOF > "$CONFIG_PATH"
{
  "unified_root": ${UNIFIED_ROOT:-true},
  "smb_enabled": ${SMB_ENABLED:-true},
  "sftp_enabled": ${SFTP_ENABLED:-true},
  "ftp_enabled": ${FTP_ENABLED:-true},
  "ssl": ${SSL:-false},
  "certfile": "${CERTFILE:-fullchain.pem}",
  "keyfile": "${KEYFILE:-privkey.pem}",
  "max_upload_size": "${MAX_UPLOAD_SIZE:-0}",
  "fancy_ui": ${FANCY_UI:-true},
  "show_dotfiles": ${SHOW_DOTFILES:-true},
  "log_level": "${LOG_LEVEL:-info}",
  "users": [],
  "shares": [
    { "name": "storage", "path": "/storage", "read_only": false, "allowed_users": [] },
    { "name": "media",   "path": "/media",   "read_only": false, "allowed_users": [] },
    { "name": "share",   "path": "/share",   "read_only": false, "allowed_users": [] },
    { "name": "backup",  "path": "/backup",  "read_only": false, "allowed_users": [] }
  ]
}
EOF
else
    TMP_CFG=$(mktemp)
    jq \
      --arg smb "${SMB_ENABLED:-}" \
      --arg sftp "${SFTP_ENABLED:-}" \
      --arg ftp "${FTP_ENABLED:-}" \
      --arg ssl "${SSL:-}" \
      --arg cert "${CERTFILE:-}" \
      --arg key "${KEYFILE:-}" \
      --arg maxup "${MAX_UPLOAD_SIZE:-}" \
      --arg fancy "${FANCY_UI:-}" \
      --arg dot "${SHOW_DOTFILES:-}" \
      --arg logl "${LOG_LEVEL:-}" \
      '
      (if $smb != "" then .smb_enabled = ($smb | ascii_downcase == "true") else . end) |
      (if $sftp != "" then .sftp_enabled = ($sftp | ascii_downcase == "true") else . end) |
      (if $ftp != "" then .ftp_enabled = ($ftp | ascii_downcase == "true") else . end) |
      (if $ssl != "" then .ssl = ($ssl | ascii_downcase == "true") else . end) |
      (if $cert != "" then .certfile = $cert else . end) |
      (if $key != "" then .keyfile = $key else . end) |
      (if $maxup != "" then .max_upload_size = $maxup else . end) |
      (if $fancy != "" then .fancy_ui = ($fancy | ascii_downcase == "true") else . end) |
      (if $dot != "" then .show_dotfiles = ($dot | ascii_downcase == "true") else . end) |
      (if $logl != "" then .log_level = $logl else . end)
      ' "$CONFIG_PATH" > "$TMP_CFG" && mv "$TMP_CFG" "$CONFIG_PATH"
    log_info "Synced environment variables into ${CONFIG_PATH}."
fi

chmod 600 "$CONFIG_PATH" 2>/dev/null || true

cfg_val() {
    jq -r "$1" "$CONFIG_PATH"
}

# 1. Đọc cấu hình từ /data/options.json
UNIFIED_ROOT=$(cfg_val '.unified_root // true')
SMB_ENABLED=$(cfg_val '.smb_enabled // true')
SFTP_ENABLED=$(cfg_val '.sftp_enabled // true')
FTP_ENABLED=$(cfg_val '.ftp_enabled // true')
SSL=$(cfg_val '.ssl // false')
CERTFILE=$(cfg_val '.certfile // "fullchain.pem"')
KEYFILE=$(cfg_val '.keyfile // "privkey.pem"')
MAX_UPLOAD=$(cfg_val '.max_upload_size // "0"')
FANCY_UI=$(cfg_val '.fancy_ui // true')
SHOW_DOTFILES=$(cfg_val '.show_dotfiles // true')
PASV_ADDRESS="${FTP_PASV_ADDRESS:-${LAN_IP:-}}"

# 1b. Privilege mode (ROOT_ACCESS=false dùng PUID:PGID; ROOT_ACCESS=true dùng root)
RUN_AS_ROOT_VAL="${ROOT_ACCESS:-${RUN_AS_ROOT:-false}}"
PUID="${PUID:-1000}"
PGID="${PGID:-1000}"
RUN_USER="root"
RUN_GROUP="root"
addgroup -S omnidrive_users 2>/dev/null || true

if ! is_true "$RUN_AS_ROOT_VAL"; then
    [[ "$PUID" =~ ^[0-9]+$ && "$PGID" =~ ^[0-9]+$ ]] || exit_nok "PUID and PGID must be numbers (got PUID=${PUID} PGID=${PGID})."
    { [ "$PUID" -ne 0 ] && [ "$PGID" -ne 0 ]; } || exit_nok "ROOT_ACCESS=false needs a non-zero PUID/PGID."
    RUN_GROUP=$(getent group "$PGID" | cut -d: -f1)
    if [ -z "$RUN_GROUP" ]; then addgroup -g "$PGID" omnidrive >/dev/null 2>&1 || true; RUN_GROUP=omnidrive; fi
    RUN_USER=$(getent passwd "$PUID" | cut -d: -f1)
    if [ -z "$RUN_USER" ]; then
        adduser -D -H -h /var/webdav_root -s /sbin/nologin -u "$PUID" -G "$RUN_GROUP" omnidrive >/dev/null 2>&1 || true
        RUN_USER=omnidrive
    fi
    for _d in /storage /media /share /backup; do
        if [ -d "$_d" ] && [ "$(stat -c %u "$_d" 2>/dev/null)" = "0" ]; then chown "${PUID}:${PGID}" "$_d" 2>/dev/null || true; fi
    done
    log_info "Privilege mode: unprivileged (${RUN_USER}:${RUN_GROUP}, uid ${PUID}, gid ${PGID})."
else
    log_warn "Privilege mode: ROOT (ROOT_ACCESS=true) - file operations can touch anything inside the container and every mounted folder."
fi

LOCK_ROOT_VAL="${LOCK_ROOT:-true}"
export RUN_AS_ROOT="$RUN_AS_ROOT_VAL" PUID PGID LOCK_ROOT="$LOCK_ROOT_VAL"
export LAN_IP="${LAN_IP:-${FTP_PASV_ADDRESS:-}}" PUBLIC_URL="${PUBLIC_URL:-}"

# 2. Chuẩn bị thư mục gốc hợp nhất (/var/webdav_root)
mkdir -p "$ROOT_DIR"
find "${ROOT_DIR:?}" -mindepth 1 -maxdepth 1 -type l -delete

SHARES_COUNT=$(jq '.shares | length' "$CONFIG_PATH")
# Shares turned off in Settings -> Shared folders ("enabled": false) get no link (also not as /mnt/<name>)
OFF_SHARE_NAMES=$(jq -r '.shares[]? | select(.enabled == false) | .name, .path' "$CONFIG_PATH")
for (( i=0; i<SHARES_COUNT; i++ )); do
    [ "$(jq -r ".shares[$i].enabled" "$CONFIG_PATH")" = "false" ] && continue
    SHARE_NAME=$(jq -r ".shares[$i].name" "$CONFIG_PATH")
    SHARE_PATH=$(jq -r ".shares[$i].path" "$CONFIG_PATH")

    if [ ! -d "$SHARE_PATH" ]; then
        mkdir -p "$SHARE_PATH"
    fi
    ln -sfn "$SHARE_PATH" "${ROOT_DIR}/${SHARE_NAME}"
done

if [ -d "/host_root" ] && [ -n "$(ls -A /host_root 2>/dev/null)" ]; then
    ln -sfn "/host_root" "${ROOT_DIR}/host_system"
    log_info "Full Host Filesystem mounted at: /host_system (Admin only)"
fi

for dir in /mnt/*; do
    if [ -d "$dir" ]; then
        MNT_NAME=$(basename "$dir")
        printf '%s\n' "$OFF_SHARE_NAMES" | grep -qxF -e "$MNT_NAME" -e "$dir" && continue
        if [ ! -e "${ROOT_DIR}/${MNT_NAME}" ]; then
            ln -sfn "$dir" "${ROOT_DIR}/${MNT_NAME}"
            log_info "Auto-mounted volume: /mnt/${MNT_NAME} -> /${MNT_NAME} (Admin only unless added to options.json shares)"
        fi
    fi
done

# 3. Accounts provisioning + Role RBAC (admin / user) + PBKDF2/SHA-512 Hashing
if is_true "$SMB_ENABLED"; then
    mkdir -p /var/lib/samba /data/wpro/samba
    chmod 700 /data/wpro/samba
    if [ ! -L /var/lib/samba/private ]; then
        cp -a /var/lib/samba/private/. /data/wpro/samba/ 2>/dev/null || true
        rm -rf /var/lib/samba/private
        ln -s /data/wpro/samba /var/lib/samba/private
    fi
fi

cat << 'USEREOF' > /usr/local/bin/wpro_users.py
#!/usr/bin/env python3
import os, sys, json, hmac, hashlib, secrets, subprocess, re, pwd

CFG = "/data/options.json"
ROOT_DIR = "/var/webdav_root"
ADMIN_USERS_FILE = "/data/wpro/admin_users.txt"
ALL_USERS_FILE = "/data/wpro/all_users.txt"
ITER = 600000
SMB = os.environ.get("SMB_ENABLED_RESOLVED", "true") == "true"
RUN_USER = os.environ.get("RUN_USER_RESOLVED", "root")
PUID = os.environ.get("PUID", "1000")
PGID = os.environ.get("PGID", "1000")

NAME_RE = re.compile(r"^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,31}$")

# Tài khoản OmniDrive đã tạo ở lần khởi động trước. Bản Docker đổi UID của admin thành PUID (có thể < 1000,
# ví dụ Unraid 99, Synology 1026...), nên các tài khoản này không được coi là tài khoản hệ thống.
try:
    KNOWN_USERS = set(open("/data/wpro/all_users.txt", encoding="utf-8").read().split())
except Exception:
    KNOWN_USERS = set()

def is_system_account(name):
    # root, sshd, nobody... (UID < 1000 hoặc >= 60000) không bao giờ được dùng làm tài khoản OmniDrive
    if name in KNOWN_USERS:
        return name in ("root", "nobody")
    try:
        uid = pwd.getpwnam(name).pw_uid
        return uid < 1000 or uid >= 60000   # 65534 = nobody (dùng để chạy git an toàn)
    except KeyError:
        return False

def log(msg): print("[INFO] " + msg, flush=True)
def warn(msg): print("[WARN] " + msg, flush=True)

def make_hash(pw):
    salt = secrets.token_hex(16)
    h = hashlib.pbkdf2_hmac("sha512", pw.encode("utf-8"), bytes.fromhex(salt), ITER).hex()
    return "pbkdf2_sha512$%d$%s$%s" % (ITER, salt, h)

def check_hash(stored, pw):
    try:
        algo, it, salt, h = stored.split("$")
        if algo not in ("pbkdf2_sha256", "pbkdf2_sha512"):
            return False
        calc = hashlib.pbkdf2_hmac(algo.split("_")[1], pw.encode("utf-8"), bytes.fromhex(salt), int(it)).hex()
        return hmac.compare_digest(calc, h)
    except Exception:
        return False

def run(args, inp=None):
    return subprocess.run(args, input=inp, capture_output=True, text=True)

def crypt_hash(pw):
    r = run(["openssl", "passwd", "-6", "-stdin"], pw + "\n")
    return r.stdout.strip() if r.returncode == 0 and r.stdout.startswith("$6$") else ""

try:
    with open(CFG, encoding="utf-8") as f:
        cfg = json.load(f)
except Exception as e:
    print("[ERROR] cannot read options.json: %s" % e); sys.exit(1)

users = cfg.get("users") or []

env_user = os.environ.get("OMNI_USER", "").strip()
env_pass = os.environ.get("OMNI_PASS", "")
pass_file = os.environ.get("OMNI_PASS_FILE", "")
if pass_file:
    try:
        env_pass = open(pass_file, encoding="utf-8").read().rstrip("\r\n")
    except Exception as e:
        warn("OMNI_PASS_FILE unreadable: %s" % e)
if not users and not (env_user and env_pass):
    env_user, env_pass = "admin", "changeme_strong_password"
# OMNI_PASS / OMNI_PASS_FILE chỉ được áp dụng khi giá trị THAY ĐỔI so với lần áp dụng trước (so bằng dấu vân tay
# PBKDF2, không lưu mật khẩu). Nhờ vậy mật khẩu đổi trong Web UI không bị biến cũ trong compose ghi đè khi khởi động lại.
ENV_FP_FILE = "/data/wpro/env_pass_fp.json"
def make_fp(pw):
    salt = secrets.token_hex(16)
    return {"salt": salt, "hash": hashlib.pbkdf2_hmac("sha256", pw.encode("utf-8"), bytes.fromhex(salt), 100000).hex()}
def match_fp(fp, pw):
    try:
        calc = hashlib.pbkdf2_hmac("sha256", pw.encode("utf-8"), bytes.fromhex(fp["salt"]), 100000).hex()
        return hmac.compare_digest(calc, fp["hash"])
    except Exception:
        return False
env_fp_new = None
if env_user and env_pass:
    try:
        st = json.load(open(ENV_FP_FILE, encoding="utf-8"))
    except Exception:
        st = {}
    exists = any(str(u.get("username", "")).strip() == env_user and u.get("password_hash") for u in users)
    if exists and st.get("user") == env_user and match_fp(st.get("fp") or {}, env_pass):
        log("OMNI_PASS has not changed since it was last applied -> keeping the current password of %s "
            "(for example one changed in the Web UI). Set a NEW value in OMNI_PASS only when you want to reset it." % env_user)
    else:
        if users and users[0].get("username") == env_user:
            users[0]["password"] = env_pass
            users[0]["role"] = users[0].get("role") or "admin"
        else:
            users[0:1] = [{"username": env_user, "password": env_pass, "role": "admin"}] if users else [{"username": env_user, "password": env_pass, "role": "admin"}]
        env_fp_new = {"user": env_user, "fp": make_fp(env_pass)}
        log("Applied the password from %s for %s." % ("OMNI_PASS_FILE" if pass_file else "OMNI_PASS", env_user))

plain = {}
out = []
for idx, u in enumerate(users):
    name = str(u.get("username", "")).strip()
    if not NAME_RE.match(name) or name.isdigit():
        warn("Skipping invalid username %r (letters, digits, '_', '.', '-', '@', max 32 characters; must not start with '-' or '@' or be only digits)." % name); continue
    if is_system_account(name):
        warn("Skipping username %r: it is a reserved system account of the container (e.g. root, sshd). Choose another name." % name); continue
    raw_role = str(u.get("role") or "").strip().lower()
    if raw_role in ("admin", "user"):
        role = raw_role
    else:
        role = "admin" if idx == 0 else "user"

    pw = u.get("password")
    entry = {"username": name, "role": role}
    for k, v in u.items():
        if k not in ("username", "password", "password_hash", "crypt_hash", "role"):
            entry[k] = v
    if pw:
        plain[name] = str(pw)
        old = u.get("password_hash", "")
        if old and check_hash(old, str(pw)):
            entry["password_hash"] = old
            entry["crypt_hash"] = u.get("crypt_hash") or crypt_hash(str(pw))
        else:
            entry["password_hash"] = make_hash(str(pw))
            entry["crypt_hash"] = crypt_hash(str(pw))
    else:
        entry["password_hash"] = u.get("password_hash", "")
        entry["crypt_hash"] = u.get("crypt_hash", "")
        if not entry["password_hash"]:
            warn("User %s has no password: skipped" % name); continue
    out.append(entry)

if not out:
    print("[ERROR] you must define at least one account under 'users' in %s" % CFG); sys.exit(1)

# Từ chối khởi động khi còn mật khẩu mặc định (đã công khai trong tài liệu)
default_users = [e["username"] for e in out if check_hash(e["password_hash"], "changeme_strong_password")]
if default_users:
    print("[ERROR] Account(s) %s still use the DEFAULT password 'changeme_strong_password'. "
          "For your safety OmniDrive Pro will not start with it: set a new OMNI_PASS (or a new 'password' for these users in "
          "/data/options.json) and restart the container." % ", ".join(default_users), flush=True)
    sys.exit(3)

# Đảm bảo luôn có ít nhất 1 admin
if not any(e.get("role") == "admin" for e in out):
    out[0]["role"] = "admin"
    warn("No user had role 'admin'; promoted first user '%s' to admin." % out[0]["username"])

cfg["users"] = out
tmp = CFG + ".tmp"
with open(tmp, "w", encoding="utf-8") as f:
    json.dump(cfg, f, indent=2)
os.chmod(tmp, 0o600)
os.replace(tmp, CFG)

if env_fp_new:
    with open(ENV_FP_FILE + ".tmp", "w", encoding="utf-8") as f:
        json.dump(env_fp_new, f)
    os.chmod(ENV_FP_FILE + ".tmp", 0o600)
    os.replace(ENV_FP_FILE + ".tmp", ENV_FP_FILE)

admin_names = [e["username"] for e in out if e.get("role") == "admin"]
all_names = [e["username"] for e in out]
with open(ADMIN_USERS_FILE, "w", encoding="utf-8") as f:
    f.write(" ".join(admin_names) + "\n")
os.chmod(ADMIN_USERS_FILE, 0o600)
with open(ALL_USERS_FILE, "w", encoding="utf-8") as f:
    f.write(" ".join(all_names) + "\n")
os.chmod(ALL_USERS_FILE, 0o600)


for e in out:
    name = e["username"]
    is_adm = (e.get("role") == "admin")
    shell = "/bin/bash" if is_adm else "/sbin/nologin"
    grp = "root" if is_adm else "omnidrive_users"
    if run(["id", name]).returncode != 0:
        run(["adduser", "-D", "-H", "-h", ROOT_DIR, "-s", shell, "-G", grp, name])
    else:
        run(["usermod", "-s", shell, "-g", grp, name])

    if is_adm:
        if name in plain:
            r = run(["chpasswd"], "%s:%s\n" % (name, plain[name]))
        elif e.get("crypt_hash"):
            r = run(["chpasswd", "-e"], "%s:%s\n" % (name, e["crypt_hash"]))
        else:
            r = None
        if r is not None and r.returncode != 0:
            warn("Could not set system password of admin %s (SFTP/FTP may fail): %s" % (name, r.stderr.strip()))
        if RUN_USER != "root":
            try:
                lines = open("/etc/passwd").read().splitlines()
                for i, ln in enumerate(lines):
                    f = ln.split(":")
                    if f[0] == name and len(f) >= 4:
                        f[2], f[3] = PUID, PGID
                        lines[i] = ":".join(f)
                open("/etc/passwd", "w").write("\n".join(lines) + "\n")
            except Exception as ex:
                warn("uid/gid rewrite failed for %s: %s" % (name, ex))
    else:
        # Khóa mật khẩu hệ thống cho tài khoản user thường (chỉ dùng Web UI/WebDAV/SMB theo phân quyền)
        run(["passwd", "-l", name])

    if SMB:
        if name in plain:
            run(["smbpasswd", "-a", "-s", name], "%s\n%s\n" % (plain[name], plain[name]))
            run(["smbpasswd", "-e", name])
        elif run(["pdbedit", "-L", "-u", name]).returncode == 0:
            run(["smbpasswd", "-e", name])
        else:
            warn("SMB password of %s is not stored yet. Set a temporary 'password' in options.json and restart." % name)

    log("Provisioned account: %s (role=%s)" % (name, e["role"]))
USEREOF

SMB_ENABLED_RESOLVED="$SMB_ENABLED" RUN_USER_RESOLVED="$RUN_USER" python3 /usr/local/bin/wpro_users.py || exit_nok "Account provisioning failed (see the error above)."

# Tự xoá OMNI_PASS khỏi docker-compose.yml (chỉ khi file compose được mount vào /compose/docker-compose.yml
# hoặc đường dẫn trong OMNI_COMPOSE_FILE). Mật khẩu đã được băm trong /data nên không cần giữ bản rõ trong compose.
cat << 'SCRUBEOF' > /usr/local/bin/wpro_compose_scrub.py
#!/usr/bin/env python3
import os, re, sys
path = os.environ.get("OMNI_COMPOSE_FILE", "").strip() or "/compose/docker-compose.yml"
if not os.path.isfile(path):
    print("[INFO] OMNI_PASS is still set in your compose file (plain text). It is no longer needed: the password is stored "
          "hashed in ./data. Remove it yourself, or mount the compose file to /compose/docker-compose.yml and "
          "OmniDrive Pro removes it automatically.", flush=True)
    sys.exit(0)
LIST = re.compile(r"""^(\s*)-\s*["']?OMNI_PASS=(.*)$""")
MAP = re.compile(r"""^(\s*)["']?OMNI_PASS["']?\s*:(.*)$""")
NOTE = "# OMNI_PASS removed by OmniDrive Pro: the password is stored hashed in ./data (change it in the Web UI > Security)"
try:
    with open(path, "r", encoding="utf-8") as f:
        lines = f.read().splitlines(True)
except Exception as e:
    print("[WARN] Could not read %s: %s" % (path, e), flush=True); sys.exit(0)
out, removed, kept = [], 0, 0
for ln in lines:
    body = ln.rstrip("\r\n")
    m = LIST.match(body) or MAP.match(body)
    if not m:
        out.append(ln); continue
    val = m.group(2).strip().strip("'\"")
    # Giữ nguyên: tham chiếu biến (${OMNI_PASS} trong file .env) hoặc khối nhiều dòng (| >) để không làm hỏng YAML
    if "${" in val or val[:1] in ("|", ">"):
        kept += 1; out.append(ln); continue
    out.append(m.group(1) + NOTE + (ln[len(body):] or "\n")); removed += 1
if removed:
    try:
        # Ghi đè tại chỗ (giữ inode/quyền sở hữu) để hoạt động với bind mount một file
        with open(path, "r+", encoding="utf-8") as f:
            f.seek(0); f.write("".join(out)); f.truncate()
        print("[INFO] Removed OMNI_PASS from %s. It takes effect the next time the container is recreated "
              "(docker compose up -d); the running container is not affected." % path, flush=True)
    except Exception as e:
        print("[WARN] Could not update %s (mounted read-only?): %s" % (path, e), flush=True)
if kept:
    print("[INFO] OMNI_PASS in %s refers to another file (e.g. .env) or is a multi-line value: left unchanged, "
          "remove it there yourself." % path, flush=True)
SCRUBEOF
chmod 700 /usr/local/bin/wpro_compose_scrub.py
if [ -n "${OMNI_PASS:-}" ]; then python3 /usr/local/bin/wpro_compose_scrub.py || true; fi

ADMIN_USERS=$(cat /data/wpro/admin_users.txt 2>/dev/null | tr -s ' ' | xargs || true)
ALL_USERS=$(cat /data/wpro/all_users.txt 2>/dev/null | tr -s ' ' | xargs || true)

if is_true "$LOCK_ROOT_VAL"; then
    chmod 0555 "$ROOT_DIR" || true
    log_info "Root lock: ON (nothing can be created directly at Root; use a share / folder)."
else
    chmod 0775 "$ROOT_DIR" || true
fi

# 4. Khởi động SMB / Samba Server (Port 445) - Thực thi valid users & read_only
if is_true "$SMB_ENABLED"; then
    mkdir -p /var/lib/samba/private /var/log/samba /run/samba
    ROOT_WRITABLE="yes"
    is_true "$LOCK_ROOT_VAL" && ROOT_WRITABLE="no"
    # iPhone / iPad Files app and macOS Finder: without vfs_fruit the iOS Files app lists the shares but cannot
    # open them ("Content Unavailable"). Same modules as the Home Assistant Samba add-on (apple_compatibility_mode).
    # Needs xattr support (ext4 / btrfs / xfs / zfs); for exFAT / NTFS disks set SMB_APPLE_COMPAT=false.
    # Samba log detail (/var/log/samba/log.smbd): 1 = errors; 3 = every request + its NT_STATUS (to find why a
    # client fails; noisy, set it back afterwards)
    SMB_LOG_LEVEL="${SMB_LOG_LEVEL:-1}"; [[ "$SMB_LOG_LEVEL" =~ ^[0-9]{1,2}$ ]] || SMB_LOG_LEVEL=1
    SMB_APPLE=""
    if is_true "${SMB_APPLE_COMPAT:-true}"; then
        SMB_APPLE="   vfs objects = catia fruit streams_xattr
   fruit:aapl = yes
   fruit:nfs_aces = no
   fruit:metadata = stream
   fruit:model = MacSamba
   fruit:posix_rename = yes
   fruit:veto_appledouble = no
   fruit:wipe_intentionally_left_blank_rfork = yes
   fruit:delete_empty_adfiles = yes"
    fi
    # smb.conf is written by /usr/local/bin/wpro_smbconf.sh: here at start, and again by the API when a folder is
    # turned on / off or made read-only in Settings -> Shared folders (with --reload: smbd re-reads it, no restart).
    {
        echo '#!/bin/bash'
        echo '# Generated by entrypoint.sh: writes /etc/samba/smb.conf from the shares in options.json'
        printf '%s=%q\n' RUN_USER "$RUN_USER" RUN_GROUP "$RUN_GROUP" ROOT_DIR "$ROOT_DIR" CONFIG_PATH "$CONFIG_PATH" \
            ROOT_WRITABLE "$ROOT_WRITABLE" SMB_LOG_LEVEL "$SMB_LOG_LEVEL" SMB_APPLE "$SMB_APPLE"
        cat <<'SMBCONF'
ADMIN_USERS=$(cat /data/wpro/admin_users.txt 2>/dev/null | tr -s ' ' | xargs || true)
ALL_USERS=$(cat /data/wpro/all_users.txt 2>/dev/null | tr -s ' ' | xargs || true)
OUT=/etc/samba/smb.conf.tmp
cat <<EOF > "$OUT"
[global]
   workgroup = WORKGROUP
   server string = OmniDrive Pro (Docker Storage Hub)
   security = user
   map to guest = Never
   smb encrypt = desired
   min protocol = SMB2
   unix extensions = no
   wide links = yes
   follow symlinks = yes
   force user = ${RUN_USER}
   force group = ${RUN_GROUP}
   create mask = 0664
   directory mask = 0775
   load printers = no
   printing = bsd
   printcap name = /dev/null
   disable spoolss = yes
   log level = ${SMB_LOG_LEVEL}
${SMB_APPLE}

[OmniDrive]
   path = ${ROOT_DIR}
   browseable = yes
   writable = ${ROOT_WRITABLE}
   guest ok = no
   valid users = ${ADMIN_USERS}
EOF

# Turned off in Settings -> Shared folders ("enabled": false): no share, also not as an automatic /mnt/<name> share
OFF=$(jq -r '.shares[]? | select(.enabled == false) | .name, .path' "$CONFIG_PATH")
SHARES_COUNT=$(jq '.shares | length' "$CONFIG_PATH")
for (( i=0; i<SHARES_COUNT; i++ )); do
    [ "$(jq -r ".shares[$i].enabled" "$CONFIG_PATH")" = "false" ] && continue
    SHARE_NAME=$(jq -r ".shares[$i].name" "$CONFIG_PATH")
    SHARE_PATH=$(jq -r ".shares[$i].path" "$CONFIG_PATH")
    READ_ONLY=$(jq -r ".shares[$i].read_only" "$CONFIG_PATH")
    ADMIN_ONLY=$(jq -r ".shares[$i].admin_only" "$CONFIG_PATH")
    ALLOWED_STR=$(jq -r "(.shares[$i].allowed_users // []) | map(select(. != null and . != \"\")) | join(\" \")" "$CONFIG_PATH")
    WRITABLE="yes"
    [ "$READ_ONLY" = "true" ] && WRITABLE="no"
    if [ "$ADMIN_ONLY" = "true" ]; then
        VALID_USERS="$ADMIN_USERS"
    elif [ -n "$ALLOWED_STR" ]; then
        VALID_USERS=$(printf '%s %s\n' "$ADMIN_USERS" "$ALLOWED_STR" | tr ' ' '\n' | awk 'NF && !seen[$0]++' | tr '\n' ' ' | xargs)
    else
        VALID_USERS="$ALL_USERS"
    fi
    cat <<EOF >> "$OUT"

[${SHARE_NAME}]
   path = ${SHARE_PATH}
   browseable = yes
   writable = ${WRITABLE}
   guest ok = no
   valid users = ${VALID_USERS}
   force user = ${RUN_USER}
   force group = ${RUN_GROUP}
EOF
done

if [ -d "/host_root" ] && [ -n "$(ls -A /host_root 2>/dev/null)" ]; then
    cat <<EOF >> "$OUT"

[host_system]
   path = /host_root
   browseable = yes
   writable = yes
   guest ok = no
   valid users = ${ADMIN_USERS}
   force user = ${RUN_USER}
   force group = ${RUN_GROUP}
EOF
fi

for dir in /mnt/*; do
    [ -d "$dir" ] || continue
    MNT_NAME=$(basename "$dir")
    printf '%s\n' "$OFF" | grep -qxF -e "$MNT_NAME" -e "$dir" && continue
    grep -q "^\[${MNT_NAME}\]" "$OUT" && continue
    cat <<EOF >> "$OUT"

[${MNT_NAME}]
   path = ${dir}
   browseable = yes
   writable = yes
   guest ok = no
   valid users = ${ADMIN_USERS}
   force user = ${RUN_USER}
   force group = ${RUN_GROUP}
EOF
done

mv -f "$OUT" /etc/samba/smb.conf
# --reload [share ...]: smbd re-reads smb.conf, but a client that is already connected keeps the old settings of a share
# (read only / read & write, on / off) until it reconnects. Closing only the share ("close-share") leaves the iPhone
# Files app on "Content Unavailable" until the server is added again, so the client's whole connection is dropped
# instead (like a short network loss): the Files app, Finder and Windows reconnect by themselves with the new settings.
if [ "${1:-}" = "--reload" ]; then
    shift
    smbcontrol smbd reload-config >/dev/null 2>&1 || true
    for share in "$@"; do
        smbstatus -S --json 2>/dev/null | jq -r --arg s "$share" '.tcons[]? | select(.service == $s) | .server_id.pid' 2>/dev/null \
            | sort -u | while read -r pid; do
                [ -n "$pid" ] && [ "$pid" != "$$" ] && kill -TERM "$pid" 2>/dev/null || true
            done
    done
fi
SMBCONF
    } > /usr/local/bin/wpro_smbconf.sh
    chmod 700 /usr/local/bin/wpro_smbconf.sh
    /usr/local/bin/wpro_smbconf.sh

    supervise "Samba (smbd)" 1 smbd --foreground --no-process-group
    SMBD_PID=$SUPERVISE_PID
    log_info "Protocol [SMB/Samba] active on port 445 (RBAC valid users enforced)"
fi

# 5. Khởi động SFTP / OpenSSH Server (Port 2222) - Chỉ cho phép Admin
if is_true "$SFTP_ENABLED"; then
    ssh-keygen -A >/dev/null 2>&1
    mkdir -p /run/sshd
    cat <<EOF > /etc/ssh/sshd_config
Port 2222
Protocol 2
PermitRootLogin no
AllowUsers ${ADMIN_USERS}
PasswordAuthentication yes
PubkeyAuthentication yes
ChallengeResponseAuthentication no
UsePAM no
Subsystem sftp internal-sftp
AllowTcpForwarding no
X11Forwarding no
ForceCommand internal-sftp -d ${ROOT_DIR}
EOF
    supervise "SFTP (sshd)" 1 /usr/sbin/sshd -D -e
    SSHD_PID=$SUPERVISE_PID
    log_info "Protocol [SFTP] active on port 2222 (Admin only: ${ADMIN_USERS})"
fi

# 6. Khởi động FTP / vsftpd Server (Port 2121) - Sửa lỗi symlink với chroot_local_user=NO & giới hạn Admin
if is_true "$FTP_ENABLED"; then
    mkdir -p /var/run/vsftpd/empty /etc/vsftpd
    printf '%s\n' ${ADMIN_USERS} > /etc/vsftpd/allowed_users
    chmod 600 /etc/vsftpd/allowed_users
    cat <<EOF > /etc/vsftpd/vsftpd.conf
listen=YES
listen_ipv6=NO
listen_port=2121
anonymous_enable=NO
local_enable=YES
write_enable=YES
local_umask=022
local_root=${ROOT_DIR}
chroot_local_user=NO
userlist_enable=YES
userlist_deny=NO
userlist_file=/etc/vsftpd/allowed_users
pasv_enable=YES
pasv_min_port=21000
pasv_max_port=21002
seccomp_sandbox=NO
EOF
    if [ -n "$PASV_ADDRESS" ]; then
        echo "pasv_address=${PASV_ADDRESS}" >> /etc/vsftpd/vsftpd.conf
    fi
    FTP_TLS_MODE=$(echo "${FTP_TLS:-optional}" | tr 'A-Z' 'a-z')
    case "$FTP_TLS_MODE" in optional|required|off) ;; *) exit_nok "FTP_TLS must be optional, required or off (got '${FTP_TLS}')." ;; esac
    if [ "$FTP_TLS_MODE" != "off" ]; then
        FTP_CRT=""; FTP_KEY=""
        if [ -f "/ssl/${CERTFILE}" ] && [ -f "/ssl/${KEYFILE}" ]; then
            FTP_CRT="/ssl/${CERTFILE}"; FTP_KEY="/ssl/${KEYFILE}"
        else
            FTP_CRT="/data/wpro/ftp-cert.pem"; FTP_KEY="/data/wpro/ftp-key.pem"
            if [ ! -s "$FTP_CRT" ] || [ ! -s "$FTP_KEY" ]; then
                openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=omnidrive-pro" \
                    -keyout "$FTP_KEY" -out "$FTP_CRT" >/dev/null 2>&1 || true
                chmod 600 "$FTP_KEY" 2>/dev/null || true
            fi
        fi
        if [ -s "$FTP_CRT" ] && [ -s "$FTP_KEY" ]; then
            FORCE="NO"; [ "$FTP_TLS_MODE" = "required" ] && FORCE="YES"
            cat <<EOF >> /etc/vsftpd/vsftpd.conf
ssl_enable=YES
rsa_cert_file=${FTP_CRT}
rsa_private_key_file=${FTP_KEY}
allow_anon_ssl=NO
force_local_logins_ssl=${FORCE}
force_local_data_ssl=${FORCE}
ssl_sslv2=NO
ssl_sslv3=NO
ssl_tlsv1=NO
ssl_ciphers=HIGH
require_ssl_reuse=NO
EOF
            log_info "FTPS (explicit TLS) enabled, mode: ${FTP_TLS_MODE} (Admin only: ${ADMIN_USERS})."
        elif [ "$FTP_TLS_MODE" = "required" ]; then
            exit_nok "FTP_TLS=required but no TLS certificate could be created."
        else
            log_warn "Could not create an FTPS certificate: FTP stays unencrypted."
        fi
    else
        log_warn "FTP_TLS=off: FTP passwords and files are sent in clear text."
    fi
    supervise "FTP (vsftpd)" 1 vsftpd /etc/vsftpd/vsftpd.conf
    VSFTPD_PID=$SUPERVISE_PID
    log_info "Protocol [FTP] active on port 2121 (Passive ports: 21000-21002)"
fi

# 7. SSL/TLS for WebDAV & Web UI (the web server gets the files in step 10)
if is_true "$SSL"; then
    if [ ! -f "/ssl/${CERTFILE}" ] || [ ! -f "/ssl/${KEYFILE}" ]; then
        exit_nok "SSL certificate not found at /ssl/${CERTFILE} or /ssl/${KEYFILE}"
    fi
    log_info "Security mode: HTTPS (SSL/TLS) enabled."
else
    log_info "Connection mode: standard HTTP (compatible with Cloudflare Tunnel / Reverse Proxy)."
fi

git config --system --add safe.directory '*' || true

# nginx and the Python API were removed (Go migration, wave 3): the old switches do nothing any more
case "${ODP_SERVER:-${WEB_SERVER:-}},${ODP_API:-}" in
    *nginx*|*python*) log_warn "ODP_SERVER=nginx / ODP_API=python are no longer available: the built-in Go web server and API are used." ;;
esac

# 8. API (sign-in, permissions, /__wpro_api/*): "omnidrive api" on 127.0.0.1, as root (it reads options.json with the
# password hashes, sets SFTP / FTP / SMB passwords, fixes the root links). Separate from the web server, which runs
# as RUN_USER so that files written through WebDAV belong to the user.
API_ARGS=(api -listen "127.0.0.1:${API_PORT}" -root "${ROOT_DIR}" -data "${WPRO_DATA}" -config /data/options.json)
if ! /usr/local/bin/omnidrive "${API_ARGS[@]}" -check; then
    exit_nok "Stopping container due to an API configuration error."
fi
supervise "OmniDrive API" 0 /usr/local/bin/omnidrive "${API_ARGS[@]}"
API_PID=$SUPERVISE_PID
log_info "Started OmniDrive Pro API on 127.0.0.1:${API_PORT}"

# 9. Real client IP behind a reverse proxy / Cloudflare Tunnel. Only 127.0.0.1 is trusted by default: trusting the
# Docker range (172.16.0.0/12) would let LAN clients fake X-Forwarded-For to dodge the sign-in limits. Behind
# Cloudflared / NPM / Traefik, list the proxy's IP / range.
TRUSTED_PROXIES="${TRUSTED_PROXIES:-127.0.0.1}"
REAL_IP_HEADER="${REAL_IP_HEADER:-X-Forwarded-For}"

# 10. Web server (WebDAV, folder pages, UI files, API proxy + sign-in check, audit log, root lock, real IP, TLS).
# WebDAV properties (PROPPATCH): own folder, written by the server after it switched to RUN_USER
mkdir -p "${WPRO_DATA}/webdav" && chown "${RUN_USER}:${RUN_GROUP}" "${WPRO_DATA}/webdav" && chmod 700 "${WPRO_DATA}/webdav"
WEB_ARGS=(-listen ":${WEBDAV_PORT}" -root "${ROOT_DIR}" -ui "${UI_DIR}"
          -api "127.0.0.1:${API_PORT}" -audit "${WPRO_DATA}/audit.jsonl" -max-upload "${MAX_UPLOAD}"
          -props "${WPRO_DATA}/webdav/props.db" -user "${RUN_USER}" -group "${RUN_GROUP}")
is_true "$SHOW_DOTFILES" && WEB_ARGS+=(-show-dotfiles)
is_true "$FANCY_UI" || WEB_ARGS+=(-fancy=false)
is_true "$LOCK_ROOT_VAL" && WEB_ARGS+=(-lock-root)
is_true "$SSL" && WEB_ARGS+=(-tls-cert "/ssl/${CERTFILE}" -tls-key "/ssl/${KEYFILE}")
if [ -n "$TRUSTED_PROXIES" ] && [ "${TRUSTED_PROXIES,,}" != "none" ]; then
    if [[ "$REAL_IP_HEADER" =~ ^[A-Za-z0-9-]+$ ]]; then
        WEB_ARGS+=(-trusted-proxies "${TRUSTED_PROXIES}" -real-ip-header "${REAL_IP_HEADER}")
        log_info "Real client IP enabled (trusted proxies: ${TRUSTED_PROXIES}, header: ${REAL_IP_HEADER})."
    else
        log_warn "Ignoring REAL_IP_HEADER=${REAL_IP_HEADER}: not a header name; client IP detection disabled."
    fi
fi
if ! /usr/local/bin/omnidrive "${WEB_ARGS[@]}" -check; then
    exit_nok "Stopping container due to a web server configuration error."
fi
log_info "OmniDrive Pro v${APP_VERSION} is ready on port ${WEBDAV_PORT}!"
/usr/local/bin/omnidrive "${WEB_ARGS[@]}" &
WEB_PID=$!
wait "${WEB_PID}"
