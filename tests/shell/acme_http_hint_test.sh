#!/usr/bin/env bash
# Checks that a failed port-80 certificate request names the real cause in Chinese, the same
# way in install.sh and x-ui.sh (each script carries its own copy of the helper).
set -u
root="$(cd "$(dirname "$0")/../.." && pwd)"
failures=0
expect() {
    local name="$1" got="$2" want="$3"
    if [[ "$got" != "$want" ]]; then
        echo "FAIL: $name: got [$got], want [$want]"
        failures=$((failures + 1))
    fi
}

for script in x-ui.sh install.sh; do
    unset -f acme_http_error_hint
    eval "$(sed -n '/^acme_http_error_hint() {/,/^}/p' "$root/$script")"
    if ! declare -F acme_http_error_hint > /dev/null; then
        echo "FAIL: acme_http_error_hint not found in $script"
        failures=$((failures + 1))
        continue
    fi
    hint() { acme_http_error_hint <(printf '%s\n' "$1"); }
    expect "$script NXDOMAIN" \
        "$(hint 'Verify error:DNS problem: NXDOMAIN looking up A for test-xui.example.com - check that a DNS record exists for this domain')" \
        "域名还没有解析：到域名商或 Cloudflare 加一条 A 记录，指向这台服务器的 IP，等几分钟再试。"
    expect "$script firewall timeout" \
        "$(hint 'Verify error:203.0.113.5: Fetching http://a.example.com/.well-known/acme-challenge/x: Timeout during connect (likely firewall problem)')" \
        "Let's Encrypt 连不上这台服务器的 80 端口：商家封了 80，或后台安全组没放行。可以改用 Cloudflare 方式。"
    expect "$script connection refused" \
        "$(hint 'Verify error:203.0.113.5: Fetching http://a.example.com/.well-known/acme-challenge/x: Connection refused')" \
        "Let's Encrypt 连不上这台服务器的 80 端口：商家封了 80，或后台安全组没放行。可以改用 Cloudflare 方式。"
    expect "$script answered by another host" \
        "$(hint 'Verify error:104.21.3.4: Invalid response from http://a.example.com/.well-known/acme-challenge/x: 404')" \
        "80 端口有回应，但不是这台服务器在回答：核对域名的 A 记录是不是这台服务器的 IP；用 Cloudflare 的话把橙色云朵关成灰色。"
    expect "$script port busy" \
        "$(hint 'tcp port 80 is already used by (nginx)')" \
        "这台服务器的 80 端口被别的程序占着（比如 nginx），先停掉它再申请。"
    expect "$script rate limit" \
        "$(hint 'Error creating new order :: too many certificates already issued for exact set of domains')" \
        "Let's Encrypt 申请次数超限，等一段时间（通常一周内）再试。"
    expect "$script unknown error stays empty" "$(hint 'Something else went wrong')" ""
done

if ((failures > 0)); then
    echo "$failures failure(s)"
    exit 1
fi
echo "acme http hint tests passed"
