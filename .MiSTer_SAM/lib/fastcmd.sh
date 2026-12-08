# SPDX-License-Identifier: GPL-3.0-or-later
# Bash client for the warm owner's RAM command mailbox (sam/owner_commands.py).
# A Python client costs about a second per command on a busy DE10-Nano. This
# path handles only the common case, a verified live owner that advertises its
# mailbox; anything else returns 2 so the caller uses the Python gateway.
# The Bash engine owns its tmux pane and reads keys from it. Send keys to the
# owner's exact pane ID (never the session name), and give Stop to the
# owner-bound backend (status 3, with sam_fast_pid/sam_fast_start set).
sam_fast_bash_engine() {
    local action=$1 key line pane pane_pid found=
    case "$action" in
        stop|exit_to_menu) sam_fast_pid=$pid sam_fast_start=$start; return 3 ;;
        next) key=n ;; previous) key=p ;; mute) key=m ;;
        *) return 2 ;;
    esac
    command -v tmux >/dev/null || return 2
    while read -r pane pane_pid; do
        [[ "$pane_pid" == "$pid" && "$pane" =~ ^%[0-9]+$ ]] || continue
        [[ -z "$found" ]] || return 1
        found=$pane
    done < <(timeout 2 tmux list-panes -t =SAM -F '#{pane_id} #{pane_pid}' 2>/dev/null)
    [[ -n "$found" ]] || return 1
    # Pane IDs are never reused by this tmux server; recheck the owner itself.
    sam_fast_owner_alive || return 1
    timeout 2 tmux send-keys -t "$found" "$key"
}

sam_fast_command() { # next|skip|previous|mute|stop|exit_to_menu
    local action=${1,,} runtime=${SAM_TMP_ROOT:-/tmp/.SAM_tmp} line pid= start= launch=0 stat_line fields
    local session commands receipts marker_pid= marker_start= token= uptime rest request ack reply prefix=req- timeout=2
    local deadline now wait_fd
    case "$action" in
        skip) action=next ;;
        next|previous|mute) ;;
        stop|exit_to_menu) prefix=req-urgent- timeout=20 ;;
        *) return 2 ;;
    esac
    [[ -r "$runtime/session-owner" && ! -L "$runtime/session-owner" ]] || return 2
    while IFS= read -r line; do
        case "$line" in
            pid=*) [[ -z "$pid" ]] || return 2; pid=${line#*=} ;;
            start=*) [[ -z "$start" ]] || return 2; start=${line#*=} ;;
            launch=*) launch=${line#*=} ;;
        esac
    done < "$runtime/session-owner"
    [[ "$pid" =~ ^[1-9][0-9]{0,19}$ && "$start" =~ ^[0-9]{1,20}$ && "$launch" =~ ^[0-9]{1,20}$ ]] || return 2
    sam_fast_owner_alive() {
        IFS= read -r stat_line < "/proc/$pid/stat" 2>/dev/null || return 1
        [[ "$stat_line" == "$pid ("* ]] || return 1
        read -ra fields <<< "${stat_line##*) }"
        [[ "${fields[0]}" != [ZXx] && "${fields[19]}" == "$start" ]]
    }
    sam_fast_owner_alive || return 2
    session="$runtime/session-$pid:$start" commands="$session/commands" receipts="$runtime/engine-receipts"
    if [[ ! -e "$session/prototype-controls" ]]; then
        sam_fast_bash_engine "$action"; return $?
    fi
    [[ -r "$session/prototype-controls" && -d "$commands" && -d "$receipts" ]] || return 2
    while IFS= read -r line; do
        case "$line" in
            owner_pid=*) marker_pid=${line#*=} ;;
            owner_start=*) marker_start=${line#*=} ;;
        esac
    done < "$session/prototype-controls"
    [[ "$marker_pid:$marker_start" == "$pid:$start" ]] || return 2
    token=$(od -An -tx1 -N16 /dev/urandom) || return 2
    token=${token//[!0-9a-f]/}
    [[ ${#token} == 32 ]] || return 2
    # The owner compares against time.monotonic(). /proc/uptime (boot time)
    # never runs behind it, so the deadline is at least the intended one.
    read -r uptime rest < /proc/uptime || return 2
    [[ "$uptime" =~ ^[0-9]+(\.[0-9]+)?$ ]] || return 2
    printf -v request '{"request_id":"%s","action":"%s","owner_pid":"%s","owner_start":"%s","launch":"%s","expires":%s}' \
        "$token" "$action" "$pid" "$start" "$launch" "$((${uptime%.*} + 2)).${uptime#*.}"
    [[ "$uptime" == *.* ]] || request=${request%.*}'}'
    request_path="$commands/$prefix$token.json" ack="$receipts/ack-$pid-$start-$token.json"
    sam_fast_cleanup() { rm -f -- "$request_path" "$request_path.tmp.$$" "$ack"; }
    ( umask 077; printf '%s' "$request" > "$request_path.tmp.$$" ) && mv -f -- "$request_path.tmp.$$" "$request_path" || {
        sam_fast_cleanup; return 1; }
    # A never-ready descriptor gives read -t a fork-free 20 ms sleep.
    exec {wait_fd}<> <(:)
    # Like the Python client: requests expire after 2 s; Stop waits for cleanup.
    deadline=$((SECONDS + timeout + 1))
    while ((SECONDS <= deadline)); do
        reply=
        [[ ! -f "$ack" ]] || IFS= read -r -d '' reply < "$ack" || true
        if [[ "$reply" == *"\"request_id\":\"$token\""* && "$reply" == *"\"owner_pid\":\"$pid\""* &&
              "$reply" == *"\"owner_start\":\"$start\""* && "$reply" == *"\"launch\":\"$launch\""* ]]; then
            if [[ "$reply" == *'"state":"applied"'* || "$reply" == *'"state":"failed"'* ]]; then
                exec {wait_fd}<&-
                sam_fast_cleanup
                [[ "$reply" == *'"state":"applied"'* && "$reply" == *'"ok":true'* ]]
                return $?
            fi
        fi
        if ! sam_fast_owner_alive; then
            # Completion may land between the read and the liveness check.
            reply=
            [[ ! -f "$ack" ]] || IFS= read -r -d '' reply < "$ack" || true
            exec {wait_fd}<&-
            sam_fast_cleanup
            [[ "$reply" == *"\"request_id\":\"$token\""* && "$reply" == *'"state":"applied"'* && "$reply" == *'"ok":true'* ]]
            return $?
        fi
        read -r -t 0.02 -u "$wait_fd" _ || true
    done
    exec {wait_fd}<&-
    sam_fast_cleanup
    return 1
}
