#!/usr/bin/env bash
# Checks the port helpers in x-ui.sh that the firewall setup relies on: IME input
# normalising, port-list validation and SSH port detection (so ufw never locks us out).
set -u
root="$(cd "$(dirname "$0")/../.." && pwd)"
for fn in normalize_port_list valid_port_list detect_ssh_ports; do
    eval "$(sed -n "/^${fn}() {/,/^}/p" "$root/x-ui.sh")"
    declare -F "$fn" > /dev/null || {
        echo "FAIL: $fn not found in x-ui.sh"
        exit 1
    }
done

failures=0
expect() {
    local name="$1" got="$2" want="$3"
    if [[ "$got" != "$want" ]]; then
        echo "FAIL: $name: got [$got], want [$want]"
        failures=$((failures + 1))
    fi
}

expect "full-width digits and Chinese commas" "$(normalize_port_list '８０，４４３、４０００１－４０００５')" "80,443,40001-40005"
expect "spaces separate ports" "$(normalize_port_list ' 22  32069 ')" "22,32069"
expect "wave dash range" "$(normalize_port_list '50001～50005')" "50001-50005"
expect "colon range as ufw writes it" "$(normalize_port_list '50001:50005')" "50001-50005"
expect "semicolons and stray commas" "$(normalize_port_list '80;;443,')" "80,443"

for ok in 80 80,443,400-500 22,32069 65535; do
    valid_port_list "$ok" || expect "valid $ok" rejected accepted
done
for bad in "" 0 70000 500-400 80,,443 abc 80- 1-70000; do
    valid_port_list "$bad" && expect "invalid [$bad]" accepted rejected
done

stub="$(mktemp -d)"
trap 'rm -rf "$stub"' EXIT
printf '#!/bin/sh\n[ "$1" = "-T" ] && printf "port 32069\\nlistenaddress 0.0.0.0:32069\\n"\n' > "$stub/sshd"
printf '#!/bin/sh\nexit 0\n' > "$stub/ss"
chmod +x "$stub/sshd" "$stub/ss"
expect "sshd config plus live session port" "$(PATH="$stub:$PATH" SSH_CONNECTION='1.2.3.4 5555 10.0.0.1 37592' detect_ssh_ports)" "32069,37592"
rm "$stub/sshd"
expect "nothing detectable falls back to 22" "$(PATH="$stub:/usr/bin:/bin" SSH_CONNECTION='' detect_ssh_ports)" "22"

if ((failures > 0)); then
    echo "$failures check(s) failed"
    exit 1
fi
echo "ok: x-ui.sh port helpers"
