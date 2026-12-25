#!/usr/bin/env bash
# Stopping the container: the cleanup() + supervise() of entrypoint.sh (or the file given, e.g. the add-on's run.sh) with
# stand-in services. One of them passes TERM on to its whole process group, as smbd does. Checks: cleanup runs once
# (inside itself its 'wait' could spin for ever), it ends in time, every service is gone, also when TERM comes 3 times.
F=${1:-$(dirname "$0")/../../entrypoint.sh}; D=$(mktemp -d); bad=0
{
    echo 'set -e; log_info() { echo "$*"; }; log_warn() { echo "$*"; }; bashio::log.info() { echo "$*"; }; bashio::log.warning() { echo "$*"; }'
    echo 'WEB_PID=; API_PID=; SMBD_PID=; SSHD_PID=; VSFTPD_PID='
    sed -n '/^cleanup() {/,/^trap cleanup/p; /^supervise() {/,/^}/p' "$F"
    cat <<'SH'
svc() { bash -c 'trap "$1" TERM; echo $$ >> '"$PIDS"'; while :; do sleep 0.05; done' "$1" "$2"; }
supervise smbd 1 bash -c 'trap "trap : TERM; kill -TERM 0; exit 0" TERM; echo $$ >> "$PIDS"; while :; do sleep 0.05; done'; SMBD_PID=$SUPERVISE_PID
supervise sshd 1 bash -c 'echo $$ >> "$PIDS"; exec sleep 1000'; SSHD_PID=$SUPERVISE_PID
supervise api 0 bash -c 'trap "sleep 0.2; exit 0" TERM; echo $$ >> "$PIDS"; while :; do sleep 0.05; done'; API_PID=$SUPERVISE_PID
bash -c 'trap "sleep 0.3; exit 0" TERM; echo $$ >> "$PIDS"; while :; do sleep 0.05; done' &
WEB_PID=$!
echo $$ > "$PIDS.main"; echo "$SMBD_PID $SSHD_PID $API_PID" >> "$PIDS.sup"
wait "$WEB_PID"
SH
} | sed '/^svc() /d' > "$D/run.sh"
grep -q '^cleanup' "$D/run.sh" && grep -q '^supervise() {' "$D/run.sh" || { echo "FAIL: cleanup() / supervise() not found in $F"; exit 1; }
alive() { [ -d "/proc/$1" ] && ! grep -q '^State:.Z' "/proc/$1/status" 2>/dev/null; }
for times in 1 3 1 3; do
    export PIDS="$D/pids.$RANDOM"
    setsid bash "$D/run.sh" > "$D/out" 2>&1 < /dev/null &
    for _ in $(seq 100); do [ "$(cat "$PIDS" 2>/dev/null | wc -l)" = 4 ] && [ -s "$PIDS.main" ] && break; sleep 0.05; done
    M=$(cat "$PIDS.main"); S0=$(date +%s%N)
    for _ in $(seq "$times"); do kill -TERM "$M" 2>/dev/null; sleep 0.05; done
    for _ in $(seq 100); do alive "$M" || break; sleep 0.05; done
    ms=$(( ($(date +%s%N) - S0) / 1000000 )); left=""; sleep 0.1
    for p in $(cat "$PIDS" "$PIDS.sup" "$PIDS.main"); do alive "$p" && { left="$left $p"; kill -9 "$p"; }; done
    n=$(grep -c "Shutting down" "$D/out")
    if [ "$(wc -l < "$PIDS")" = 4 ] && [ -z "$left" ] && [ "$n" = 1 ] && [ "$ms" -lt 4000 ]; then echo "  ok   TERM x$times: stopped in $ms ms, nothing left"
    else echo "  FAIL TERM x$times: $ms ms, cleanup ran $n time(s), still running:${left:- none}"; tail -3 "$D/out"; bad=1; fi
done
# A service that keeps crashing: TERM comes while supervise() waits before the next start (first pause 4 s, up to 60 s)
{ sed '/^supervise smbd 1/,$d' "$D/run.sh"
  echo 'supervise crashing 1 false; SMBD_PID=$SUPERVISE_PID; sleep 1000 & WEB_PID=$!; echo $$ > "$PIDS.main"; wait "$WEB_PID"'; } > "$D/crash.sh"
for times in 1 2; do
    export PIDS="$D/pids.crash$times"
    setsid bash "$D/crash.sh" > "$D/out" 2>&1 < /dev/null &
    for _ in $(seq 60); do grep -q "restarting in" "$D/out" 2>/dev/null && [ -s "$PIDS.main" ] && break; sleep 0.05; done
    sleep 0.2; M=$(cat "$PIDS.main"); S0=$(date +%s%N)
    for _ in $(seq "$times"); do kill -TERM "$M" 2>/dev/null; sleep 0.05; done
    for _ in $(seq 160); do alive "$M" || break; sleep 0.05; done
    ms=$(( ($(date +%s%N) - S0) / 1000000 )); sleep 0.1; left=$(pgrep -r R,S,D -s "$M" | tr '\n' ' ')
    n=$(grep -c "Shutting down" "$D/out")
    if grep -q "restarting in" "$D/out" && [ -z "$left" ] && [ "$n" = 1 ] && [ "$ms" -lt 2000 ]; then echo "  ok   crashing service, TERM x$times: stopped in $ms ms, nothing left"
    else echo "  FAIL crashing service, TERM x$times: $ms ms, cleanup ran $n time(s), still running: ${left:-none}"; tail -3 "$D/out"; bad=1; [ -z "$left" ] || kill -9 $left; fi
done
[ $bad = 0 ] && echo "SHUTDOWN TEST PASSED" || echo "SHUTDOWN TEST FAILED"
exit $bad
