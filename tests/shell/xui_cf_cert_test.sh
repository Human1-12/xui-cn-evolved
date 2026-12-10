#!/usr/bin/env bash
# Checks the Cloudflare certificate helpers in x-ui.sh: telling a Global API Key from an
# API Token (a key sent as a token fails with "invalid domain") and the Chinese error hints.
set -u
root="$(cd "$(dirname "$0")/../.." && pwd)"
for fn in cf_key_kind acme_cf_error_hint; do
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

expect "cfk_ prefixed key" "$(cf_key_kind 'cfk_AbC123xyz')" global
expect "legacy 37-hex global key" "$(cf_key_kind '0123456789abcdef0123456789abcdef01234')" global
expect "40-char API token" "$(cf_key_kind 'Ab3_dE-fGhIjKlMnOpQrStUvWxYz0123456789AB')" token
expect "38-hex is not a legacy key" "$(cf_key_kind '0123456789abcdef0123456789abcdef012345')" token

hint() { acme_cf_error_hint <(printf '%s\n' "$1"); }
expect "invalid domain" "$(hint '[Wed Dec 10] invalid domain')" "Cloudflare 不认这个密钥，或域名不在这个 CF 账号里：核对密钥类型、邮箱和域名。"
expect "missing credentials" "$(hint "You didn't specify a Cloudflare api key and email yet.")" "没收到 Cloudflare 密钥或邮箱，请重新输入。"
expect "bad email" "$(hint 'It seems that the CF_Email=abc is not a valid email address.')" "邮箱格式不对，要填 Cloudflare 的注册邮箱。"
expect "rate limit" "$(hint 'Error creating new order :: too many certificates already issued')" "Let's Encrypt 申请次数超限，等一段时间（通常一周内）再试。"
expect "unknown error" "$(hint 'something else')" ""

# Unattended installs (XUI_SSL_MODE=cf) have no terminal: a closed stdin must cancel, not spin forever.
fake_home="$(mktemp -d)"
trap 'rm -rf "$fake_home"' EXIT
mkdir -p "$fake_home/.acme.sh"
printf '#!/bin/sh\nexit 0\n' > "$fake_home/.acme.sh/acme.sh"
chmod +x "$fake_home/.acme.sh/acme.sh"
eval "$(sed -n '/^ssl_cert_issue_CF() {/,/^}/p' "$root/x-ui.sh")"
LOGI() { :; }
LOGE() { :; }
LOGD() { :; }
HOME="$fake_home" timeout 5 bash -c "$(declare -f LOGI LOGE LOGD cf_key_kind ssl_cert_issue_CF); xui_folder=/nonexistent ssl_cert_issue_CF a.example.com" < /dev/null > /dev/null 2>&1
eof_rc=$?
expect "closed stdin cancels instead of looping" "$eof_rc" 1

if ((failures > 0)); then
    echo "$failures check(s) failed"
    exit 1
fi
echo "ok: x-ui.sh Cloudflare certificate helpers"
