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
# SFTP / FTP accounts and the web server's user may pass through this folder (webdav/, below) but not list it or read
# the log, the share links' tokens or the sessions
chmod 711 "$WPRO_DATA"
chmod 640 "$WPRO_DATA/audit.jsonl" && chmod 600 "$WPRO_DATA/shares.json"

# Theo dõi PID các dịch vụ nền để dừng êm khi Docker stop/restart container
SMBD_PID=""
SSHD_PID=""
VSFTPD_PID=""
API_PID=""
WEB_PID=""

cleanup() {
    # smbd passes the signal on to its whole process group, this script too: without this, cleanup would start again
    # inside itself and its 'wait' never end (the container was then killed after the stop timeout)
    trap '' TERM INT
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
        trap 'trap "" TERM INT; [ -n "$child" ] && kill -TERM "$child" 2>/dev/null; wait 2>/dev/null; exit 0' TERM INT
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
            # The pause is the "child" too: TERM ends it at once instead of after up to 60 s
            sleep "$delay" & child=$!
            wait "$child" || true
            child=""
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
# Last FTP data port. The container cannot see which ports are published: without the variable only the three every
# older compose file publishes are used, a client that is sent to an unpublished port hangs.
PASV_MAX_PORT="${FTP_PASV_MAX_PORT:-21002}"
if ! [[ "$PASV_MAX_PORT" =~ ^2100[0-9]$ ]]; then
    log_warn "FTP_PASV_MAX_PORT must be a number from 21000 to 21009 (got '${PASV_MAX_PORT}'): using 21002."
    PASV_MAX_PORT=21002
fi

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

# Shares of options.json that are turned on, one a line: "ok <index>" or "skip <name>: <reason>". Used for the links
# below and, copied into it, by wpro_smbconf.sh. Not served: names Samba uses itself (a second [OmniDrive] section would
# take over its "wide links = yes", so plain users could follow links out of the share), a name listed twice (Samba
# ignores upper / lower case and merges both), an empty / unusable name or path. Same rules as skippedShares() in
# server/cmd/omnidrive/api_store.go: change both.
share_list() {
    jq -r '
        def bad: test("[\\x00-\\x1f\\x7f]");
        reduce ((.shares // []) | to_entries[]) as $e ({seen: {}, out: []};
            if $e.value.enabled == false then . else
                (($e.value.name // "") | tostring) as $name | (($e.value.path // "") | tostring) as $path
                | ($name | gsub("^\\s+|\\s+$"; "") | ascii_downcase) as $key
                | (if $key == "" or $key == "." or $key == ".." or ($name | bad or test("[\\[\\]/]")) then "the name is empty or has characters that are not allowed"
                   elif $key | IN("global", "homes", "printers", "omnidrive") then "the name is reserved"
                   elif ($path | (startswith("/") | not) or bad) then "the path is empty or not an absolute path"
                   elif .seen[$key] then "another share has the same name (upper / lower case does not count)"
                   else "" end) as $why
                | if $why == "" then .seen[$key] = true | .out += ["ok \($e.key)"]
                  else .out += ["skip \($name | tojson): \($why)"] end
            end)
        | .out[]' "$CONFIG_PATH"
}

# 2. Chuẩn bị thư mục gốc hợp nhất (/var/webdav_root)
mkdir -p "$ROOT_DIR"
find "${ROOT_DIR:?}" -mindepth 1 -maxdepth 1 -type l -delete

SHARE_LIST=$(share_list)
# Shares turned off in Settings -> Shared folders ("enabled": false) get no link (also not as /mnt/<name>)
OFF_SHARE_NAMES=$(jq -r '.shares[]? | select(.enabled == false) | .name, .path' "$CONFIG_PATH")
while read -r state i; do
    [ "$state" = "skip" ] && log_warn "SHARE NOT SERVED: ${i}. Change this entry of 'shares' in ${CONFIG_PATH} and restart."
    [ "$state" = "ok" ] || continue
    SHARE_NAME=$(jq -r ".shares[$i].name" "$CONFIG_PATH")
    SHARE_PATH=$(jq -r ".shares[$i].path" "$CONFIG_PATH")

    if [ ! -d "$SHARE_PATH" ] && ! mkdir -p "$SHARE_PATH"; then
        log_warn "Share '${SHARE_NAME}': cannot create the folder ${SHARE_PATH}, no link made for it."
        continue
    fi
    # ln would put the link INSIDE a real folder of that name
    if [ -e "${ROOT_DIR}/${SHARE_NAME}" ] && [ ! -L "${ROOT_DIR}/${SHARE_NAME}" ]; then
        log_warn "Share '${SHARE_NAME}': ${ROOT_DIR}/${SHARE_NAME} is a real file or folder, no link made for it. Move or rename it and restart."
        continue
    fi
    ln -sfn "$SHARE_PATH" "${ROOT_DIR}/${SHARE_NAME}"
done <<< "$SHARE_LIST"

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

# Tài khoản từ /data/options.json (+ OMNI_USER / OMNI_PASS): lệnh Go "omnidrive users" (users.go, thay wpro_users.py)
SMB_ENABLED_RESOLVED="$SMB_ENABLED" RUN_USER_RESOLVED="$RUN_USER" /usr/local/bin/omnidrive users || exit_nok "Account provisioning failed (see the error above)."

# Tự xoá OMNI_PASS khỏi docker-compose.yml (chỉ khi file compose được mount vào /compose/docker-compose.yml
# hoặc đường dẫn trong OMNI_COMPOSE_FILE). Mật khẩu đã được băm trong /data nên không cần giữ bản rõ trong compose.
# (lệnh Go "omnidrive scrub-compose", users.go; thay wpro_compose_scrub.py)
if [ -n "${OMNI_PASS:-}" ]; then /usr/local/bin/omnidrive scrub-compose || true; fi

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
    # Links: every share runs as RUN_USER, so a link inside a share pointing outside it (common in media / backup / git
    # folders) would take its users to shares they may not open. "wide links" is therefore off, like the web server's
    # inShare; only [OmniDrive] (admins) has it on: its entries are links to the shares. Clients may not make links
    # either (SMB3 unix extensions are on by default since Samba 4.23).
    # smb.conf is written by /usr/local/bin/wpro_smbconf.sh: here at start, and again by the API when a folder is
    # turned on / off or made read-only in Settings -> Shared folders (with --reload: smbd re-reads it, no restart).
    {
        echo '#!/bin/bash'
        echo '# Generated by entrypoint.sh: writes /etc/samba/smb.conf from the shares in options.json'
        printf '%s=%q\n' RUN_USER "$RUN_USER" RUN_GROUP "$RUN_GROUP" ROOT_DIR "$ROOT_DIR" CONFIG_PATH "$CONFIG_PATH" \
            ROOT_WRITABLE "$ROOT_WRITABLE" SMB_LOG_LEVEL "$SMB_LOG_LEVEL" SMB_APPLE "$SMB_APPLE"
        declare -f share_list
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
   smb3 unix extensions = no
   follow symlinks = yes
   wide links = no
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
EOF

# An empty "valid users" lets every account in: a share nobody may open is left out instead
[ -z "$ADMIN_USERS" ] || cat <<EOF >> "$OUT"

[OmniDrive]
   path = ${ROOT_DIR}
   browseable = yes
   writable = ${ROOT_WRITABLE}
   guest ok = no
   valid users = ${ADMIN_USERS}
   wide links = yes
EOF

# Turned off in Settings -> Shared folders ("enabled": false): no share, also not as an automatic /mnt/<name> share
OFF=$(jq -r '.shares[]? | select(.enabled == false) | .name, .path' "$CONFIG_PATH")
# Names in smb.conf so far, lower case
TAKEN=$(printf '%s\n' global homes printers omnidrive)
while read -r state i; do
    [ "$state" = "ok" ] || continue    # skipped ones: logged at start by entrypoint.sh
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
    [ -n "$VALID_USERS" ] || continue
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
    TAKEN="${TAKEN}"$'\n'"${SHARE_NAME,,}"
done < <(share_list)

if [ -n "$ADMIN_USERS" ] && [ -d "/host_root" ] && [ -n "$(ls -A /host_root 2>/dev/null)" ]; then
    TAKEN="${TAKEN}"$'\n'"host_system"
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
    [ -n "$ADMIN_USERS" ] || continue
    MNT_NAME=$(basename "$dir")
    printf '%s\n' "$OFF" | grep -qxF -e "$MNT_NAME" -e "$dir" && continue
    printf '%s\n' "$TAKEN" | grep -qxF -e "${MNT_NAME,,}" && continue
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

    # Wrong passwords: Samba has no limit of its own and SMB uses the same password as the web sign-in. After
    # SMB_LOCKOUT wrong ones in 5 minutes the account is refused over SMB (only there) for 5 minutes. Samba counts per
    # account, not per device: 0 turns it off if a device with an old saved password keeps locking someone out.
    SMB_LOCKOUT="${SMB_LOCKOUT:-20}"
    if ! [[ "$SMB_LOCKOUT" =~ ^[0-9]{1,3}$ ]]; then log_warn "SMB_LOCKOUT=${SMB_LOCKOUT} is not a number from 0 to 999: using 20."; SMB_LOCKOUT=20; fi
    SMB_LOCKOUT=$((10#$SMB_LOCKOUT))
    if ! { pdbedit -P "reset count minutes" -C 5 && pdbedit -P "lockout duration" -C 5 \
            && pdbedit -P "bad lockout attempt" -C "$SMB_LOCKOUT"; } >/dev/null 2>&1; then
        log_warn "Could not set the SMB wrong-password limit."
    elif [ "$SMB_LOCKOUT" = 0 ]; then
        log_warn "SMB_LOCKOUT=0: no limit on wrong passwords over SMB."
    fi

    supervise "Samba (smbd)" 1 smbd --foreground --no-process-group
    SMBD_PID=$SUPERVISE_PID
    log_info "Protocol [SMB/Samba] active on port 445 (RBAC valid users enforced)"
fi

# 5. Khởi động SFTP / OpenSSH Server (Port 2222) - Chỉ cho phép Admin
if is_true "$SFTP_ENABLED"; then
    ssh-keygen -A >/dev/null 2>&1
    mkdir -p /run/sshd
    # No chroot: the root folder holds links to /storage, /media... which lead nowhere inside a chroot, and mounting them
    # there needs SYS_ADMIN. Admins only, as their own (not root) account; no shell, no forwarding (also not of sockets).
    # Wrong passwords: 4 a connection, each such connection adds 60 s; from 180 s on the address is refused until they
    # have passed (the built-in values, 6 tries / 5 s / 15 s, allow about 70 guesses a minute)
    cat <<EOF > /etc/ssh/sshd_config
Port 2222
Protocol 2
PermitRootLogin no
AllowUsers ${ADMIN_USERS}
PasswordAuthentication yes
MaxAuthTries 4
PerSourcePenalties authfail:60s min:180s max:600s
PubkeyAuthentication yes
ChallengeResponseAuthentication no
UsePAM no
Subsystem sftp internal-sftp
DisableForwarding yes
PermitTTY no
PermitUserRC no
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
    # Wrong passwords: vsftpd cannot lock an account; it answers each one after 5 s, closes after 3, and one address
    # has at most 12 connections (else guesses run in parallel without limit)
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
pasv_max_port=${PASV_MAX_PORT}
seccomp_sandbox=NO
delay_failed_login=5
max_login_fails=3
max_per_ip=12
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
    log_info "Protocol [FTP] active on port 2121 (Passive ports: 21000-${PASV_MAX_PORT}, publish exactly these)"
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
# PROPFIND Depth 1 in one pass (propfind.go); ODP_FAST_PROPFIND=false sends every PROPFIND to x/net/webdav again
if [ -n "${ODP_FAST_PROPFIND:-}" ] && ! is_true "$ODP_FAST_PROPFIND"; then
    WEB_ARGS+=(-fast-propfind=false)
    log_warn "ODP_FAST_PROPFIND=false: PROPFIND uses the slower generic WebDAV code."
fi
[ -n "${FRAME_ANCESTORS:-}" ] && WEB_ARGS+=(-frame-ancestors "${FRAME_ANCESTORS}")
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
