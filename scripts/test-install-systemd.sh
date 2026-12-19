#!/usr/bin/env bash
# 仅在 GitHub Actions 的一次性 Linux VM 中验证真实 systemd 安装、更新和回滚。
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true && "$(id -u)" == 0 && "$(uname -s)" == Linux ]] || {
    echo '此脚本仅允许在 GitHub Actions 的一次性 Linux VM 中以 root 运行。' >&2; exit 1;
}
version="${1:?需要当前构建版本号}"
[[ "$version" =~ ^v[0-9][A-Za-z0-9._-]*$ ]] || exit 1
cd "$(dirname "$0")/.."
repository="$PWD"
for path in /usr/local/bin/trojan /usr/bin/trojan /usr/local/etc/trojan /usr/local/lib/trojan-web /var/lib/trojan-manager /etc/trojan-web /var/backups/trojan-web /etc/systemd/system/trojan.service /etc/systemd/system/trojan-web.service /etc/systemd/system/trojan-fallback.service; do
    [[ ! -e "$path" && ! -L "$path" ]] || { echo "拒绝覆盖测试 VM 已有路径：$path" >&2; exit 1; }
done
fixture="$(mktemp -d)"
cleanup() {
    local status=$?
    trap - EXIT
    set +e
    if [[ "$status" != 0 ]]; then journalctl -u trojan -u trojan-web -n 80 --no-pager; fi
    systemctl stop trojan-web trojan trojan-fallback >/dev/null 2>&1
    systemctl disable trojan-web trojan trojan-fallback >/dev/null 2>&1
    rm -f /usr/local/bin/trojan /etc/systemd/system/trojan.service /etc/systemd/system/trojan-web.service /etc/systemd/system/trojan-fallback.service
    rm -rf /usr/bin/trojan /usr/local/etc/trojan /usr/local/lib/trojan-web /var/lib/trojan-manager /etc/trojan-web /var/backups/trojan-web "$fixture"
    systemctl daemon-reload
    exit "$status"
}
trap cleanup EXIT
umask 077
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost \
    -addext subjectAltName=DNS:localhost -keyout "$fixture/server.key" -out "$fixture/server.crt" >/dev/null 2>&1
python3 - "$fixture" "$repository/build/release" "$version" <<'PY'
import json,pathlib,sys
fixture,out,version=pathlib.Path(sys.argv[1]),pathlib.Path(sys.argv[2]),sys.argv[3]
config={'run_type':'server','local_addr':'127.0.0.1','local_port':28443,'remote_addr':'127.0.0.1','remote_port':18080,'password':[], 'log_level':1,
        'ssl':{'cert':str(fixture/'server.crt'),'key':str(fixture/'server.key'),'sni':'localhost'},
        'mysql':{'enabled':True,'server_addr':'127.0.0.1','server_port':33306,'database':'trojan_installer_test','username':'root','password':'installer-database-test-only'},
        'web_user_routing':{'test_marker':'preserve-this-draft'}}
(fixture/'config.json').write_text(json.dumps(config)+'\n')
(fixture/'admin-password').write_text('installer-admin-test-only\n')
(fixture/'web-release.json').write_text(json.dumps({'tag_name':version,'draft':False,'assets':[{'name':p.name,'state':'uploaded'} for p in out.iterdir() if p.is_file()]}))
PY
cat > "$fixture/run-installer.sh" <<'WRAPPER'
#!/usr/bin/env bash
set -euo pipefail
source "$TEST_REPOSITORY/install.sh"
download() {
    case "$1" in
        https://api.github.com/repos/StevenYangCoder/trojan-web/releases*) cp "$TEST_FIXTURE/web-release.json" "$2" ;;
        https://github.com/StevenYangCoder/trojan-web/releases/download/*) cp "$TEST_REPOSITORY/build/release/${1##*/}" "$2" ;;
        *) curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --connect-timeout 10 --max-time 300 --retry 2 "$1" -o "$2" ;;
    esac
}
if [[ "${TEST_FAIL_HEALTH:-0}" == 1 ]]; then health_check() { return 1; }; fi
main "$@"
WRAPPER
export TEST_FIXTURE="$fixture" TEST_REPOSITORY="$repository"
bash "$fixture/run-installer.sh" install --version "$version" --core-version v0.1.0-user-routing.1 \
    --config "$fixture/config.json" --admin-password-file "$fixture/admin-password" --non-interactive --port 28180
systemctl is-active --quiet trojan trojan-web
[[ "$(/usr/bin/trojan/trojan -user-routing-capabilities)" == '{"user_routing":1}' ]]
python3 - "$fixture" <<'PY'
import json,pathlib,sys,urllib.request
p=pathlib.Path(sys.argv[1]);data=json.dumps({'username':'admin','password':(p/'admin-password').read_text().strip(),'password_format':'plain'}).encode()
response=json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:28180/api/auth/login',data=data,headers={'Content-Type':'application/json'})))
(p/'token').write_text(response['token'])
PY
config_before="$(sha256sum /usr/local/etc/trojan/config.json)"
printf '\nTROJAN_WEB_ORIGINS=https://panel.example.com\n' >> /etc/trojan-web/service.env
bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.1.0-user-routing.1
[[ "$(sha256sum /usr/local/etc/trojan/config.json)" == "$config_before" ]]
grep -q '^TROJAN_WEB_ORIGINS=https://panel.example.com$' /etc/trojan-web/service.env
if TEST_FAIL_HEALTH=1 bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.1.0-user-routing.1 --port 28181; then
    echo '故障更新不应返回成功' >&2; exit 1
fi
# 回滚恢复服务是异步启动，等待原地址重新可用。
for attempt in {1..20}; do
    if curl --fail --silent http://127.0.0.1:28180/api/auth/check >/dev/null; then break; fi
    sleep 1
done
[[ "$(sha256sum /usr/local/etc/trojan/config.json)" == "$config_before" ]]
bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.1.0-user-routing.1 --mode api
python3 - "$fixture" <<'PY'
import json,pathlib,sys,urllib.request,urllib.error
p=pathlib.Path(sys.argv[1]);request=urllib.request.Request('http://127.0.0.1:28180/api/auth/loginUser',headers={'Authorization':'Bearer '+(p/'token').read_text()})
assert json.load(urllib.request.urlopen(request))['data']['username']=='admin'
try:urllib.request.urlopen('http://127.0.0.1:28180/')
except urllib.error.HTTPError as error:assert error.code in (401,404)
else:raise AssertionError('纯后端不应提供前端页面')
print('真实 systemd 首次安装、更新、回滚及纯后端切换通过；原管理员 JWT 仍有效。')
PY
