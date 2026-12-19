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
python3 scripts/verify-existing-mysql.py seed "$fixture/mysql-before.json"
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
(fixture/'core-release.json').write_text(json.dumps({'tag_name':'v0.3.0','draft':False,'assets':[{'name':name,'state':'uploaded'} for name in ['trojan-go-linux-amd64.zip','trojan-go-linux-armv8.zip','SHA256SUMS']]}))
(fixture/'admin-password').write_text('installer-admin-test-only\n')
(fixture/'web-release.json').write_text(json.dumps({'tag_name':version,'draft':False,'assets':[{'name':p.name,'state':'uploaded'} for p in out.iterdir() if p.is_file()]}))
PY
cat > "$fixture/run-installer.sh" <<'WRAPPER'
#!/usr/bin/env bash
set -euo pipefail
source "$TEST_REPOSITORY/install.sh"
download() {
    case "$1" in
        https://api.github.com/repos/StevenYangCoder/trojan-go/releases/tags/v0.3.0) cp "$TEST_FIXTURE/core-release.json" "$2" ;;
        https://api.github.com/repos/StevenYangCoder/trojan-web/releases*) cp "$TEST_FIXTURE/web-release.json" "$2" ;;
        https://github.com/StevenYangCoder/trojan-web/releases/download/*) cp "$TEST_REPOSITORY/build/release/${1##*/}" "$2" ;;
        *) curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --connect-timeout 10 --max-time 300 --retry 2 "$1" -o "$2" ;;
    esac
}
if [[ "${TEST_FAIL_HEALTH:-0}" == 1 ]]; then health_check() { return 1; }; fi
main "$@"
WRAPPER
export TEST_FIXTURE="$fixture" TEST_REPOSITORY="$repository"
bash "$fixture/run-installer.sh" install --version "$version" --core-version v0.3.0 \
    --config "$fixture/config.json" --admin-password-file "$fixture/admin-password" --non-interactive --port 28180
python3 scripts/verify-existing-mysql.py verify "$fixture/mysql-before.json"
systemctl is-active --quiet trojan trojan-web
[[ "$(/usr/bin/trojan/trojan -user-routing-capabilities)" == '{"user_routing":1}' ]]
python3 - "$fixture" <<'PY'
import json,pathlib,sys,urllib.request
p=pathlib.Path(sys.argv[1]);data=json.dumps({'username':'admin','password':(p/'admin-password').read_text().strip(),'password_format':'plain'}).encode()
response=json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:28180/api/auth/login',data=data,headers={'Content-Type':'application/json'})))
(p/'token').write_text(response['token'])
PY
python3 scripts/verify-existing-mysql.py verify "$fixture/mysql-before.json"
config_before="$(sha256sum /usr/local/etc/trojan/config.json)"
printf '\nTROJAN_WEB_ORIGINS=https://panel.example.com\n' >> /etc/trojan-web/service.env
bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.3.0
[[ "$(sha256sum /usr/local/etc/trojan/config.json)" == "$config_before" ]]
python3 scripts/verify-existing-mysql.py verify "$fixture/mysql-before.json"
grep -q '^TROJAN_WEB_ORIGINS=https://panel.example.com$' /etc/trojan-web/service.env
if TEST_FAIL_HEALTH=1 bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.3.0 --port 28181; then
    echo '故障更新不应返回成功' >&2; exit 1
fi
# 回滚恢复服务是异步启动，等待原地址重新可用。
for attempt in {1..20}; do
    if curl --fail --silent http://127.0.0.1:28180/api/auth/check >/dev/null; then break; fi
    sleep 1
done
[[ "$(sha256sum /usr/local/etc/trojan/config.json)" == "$config_before" ]]
python3 scripts/verify-existing-mysql.py verify "$fixture/mysql-before.json"
bash "$fixture/run-installer.sh" update --version "$version" --core-version v0.3.0 --mode api
python3 - "$fixture" <<'PY'
import json,pathlib,sys,urllib.request,urllib.error
p=pathlib.Path(sys.argv[1]);request=urllib.request.Request('http://127.0.0.1:28180/api/auth/loginUser',headers={'Authorization':'Bearer '+(p/'token').read_text()})
assert json.load(urllib.request.urlopen(request))['data']['username']=='admin'
try:urllib.request.urlopen('http://127.0.0.1:28180/')
except urllib.error.HTTPError as error:assert error.code in (401,404)
else:raise AssertionError('纯后端不应提供前端页面')
print('真实 systemd 首次安装、更新、回滚及纯后端切换通过；原管理员 JWT 仍有效。')
PY

# 模拟旧安装布局：保留原数据库、配置和账号，清除新安装器的版本状态后接管。
# 旧版 HTTPS 网页经 Trojan 回落管理端，迁移必须保留这条网页访问链路。
python3 - <<'PYLEGACY'
import json,pathlib
path=pathlib.Path('/usr/local/etc/trojan/config.json');config=json.loads(path.read_text());config['remote_addr']='127.0.0.1';config['remote_port']=28180;path.write_text(json.dumps(config)+'\n')
PYLEGACY
systemctl reset-failed trojan
systemctl restart trojan

rm -f /etc/trojan-web/install-state.json
cat > "$fixture/run-migration.sh" <<'MIGRATION'
#!/usr/bin/env bash
set -euo pipefail
source "$TEST_REPOSITORY/migrate.sh"
migration_download() {
    case "$1" in
        https://api.github.com/repos/StevenYangCoder/trojan-go/releases/tags/v0.3.0) cp "$TEST_FIXTURE/core-release.json" "$2" ;;
        https://api.github.com/repos/StevenYangCoder/trojan-web/releases*) cp "$TEST_FIXTURE/web-release.json" "$2" ;;
        https://github.com/StevenYangCoder/trojan-web/releases/download/*) cp "$TEST_REPOSITORY/build/release/${1##*/}" "$2" ;;
        *) curl --fail --silent --show-error --location "$1" -o "$2" ;;
    esac
}
# 加载的真实 install.sh 使用相同已构建的制品；子进程仍执行生产 main 和锁验证。
migration_execute() {
    TROJAN_INSTALL_LOCK_INHERITED=1 bash "$TEST_FIXTURE/run-installer.sh" update --no-fallback --version "$MIG_VERSION" --port 28180 --mode bundled --core-version v0.3.0
}
migration_main --apply --version "$1" --port 28180 --mode bundled --core-version v0.3.0
MIGRATION
bash "$fixture/run-migration.sh" "$version"
python3 scripts/verify-existing-mysql.py verify "$fixture/mysql-before.json"
python3 - "$fixture" <<'PYHISTORY'
import json,pathlib,sys,urllib.request
p=pathlib.Path(sys.argv[1]);request=urllib.request.Request('http://127.0.0.1:28180/api/auth/loginUser',headers={'Authorization':'Bearer '+(p/'token').read_text()})
assert json.load(urllib.request.urlopen(request))['data']['username']=='admin'
config=json.loads(pathlib.Path('/usr/local/etc/trojan/config.json').read_text())
assert config['remote_addr']=='127.0.0.1' and config['remote_port']==28180 and config['local_port']==28443
assert config['ssl']['cert']==str(p/'server.crt') and config['ssl']['key']==str(p/'server.key')
data=json.dumps({'username':'historical_user','password':'historical-client-password','password_format':'plain'}).encode()
login=json.load(urllib.request.urlopen(urllib.request.Request('http://127.0.0.1:28180/api/auth/login',data=data,headers={'Content-Type':'application/json'})))
request=urllib.request.Request('http://127.0.0.1:28180/api/trojan/user',headers={'Authorization':'Bearer '+login['token']})
users=json.load(urllib.request.urlopen(request))['Data']['userList']
assert len(users)==1 and users[0]['Username']=='historical_user' and users[0]['ID']==41
assert users[0]['Download']==123456 and users[0]['Upload']==654321 and users[0]['Quota']==-1
assert users[0]['ExpiryDate']=='2099-12-31'
import ssl
context=ssl.create_default_context(cafile=str(p/'server.crt'))
with urllib.request.urlopen('https://localhost:28443/',context=context) as response:
    assert b'<div id="app"></div>' in response.read(), '原 HTTPS 入口必须返回管理页面，不能返回 Welcome'
with urllib.request.urlopen('https://localhost:28443/api/auth/check',context=context) as response:
    assert json.load(response)['code']==200
state=json.loads(pathlib.Path('/etc/trojan-web/install-state.json').read_text())
assert state['port']=='28180' and state['fallback_enabled']=='false'
import subprocess
assert subprocess.run(['systemctl','is-active','--quiet','trojan-fallback']).returncode!=0
# 普通用户自行应用自己的规则，验证管理端与内核均未重启。
headers={'Authorization':'Bearer '+login['token'],'Content-Type':'application/json'}
def routing(method, suffix='', body=None):
    request=urllib.request.Request('http://127.0.0.1:28180/api/trojan/user/routing'+suffix, method=method, headers=headers, data=None if body is None else json.dumps(body).encode())
    return json.load(urllib.request.urlopen(request))
def pid(unit):
    return subprocess.check_output(['systemctl','show',unit,'-p','MainPID','--value'],text=True).strip()
before=(pid('trojan'),pid('trojan-web'))
assert all(value!='0' for value in before)
snapshot=routing('GET')
routing('PUT',body={'proxies':[],'rules':['MATCH,DIRECT'],'version':snapshot['version']})
routing('POST','/apply',{})
assert not routing('GET')['pending']
assert before==(pid('trojan'),pid('trojan-web')), '用户热更新不能重启服务'
result=routing('POST','/commit',{'proxies':[],'rules':['MATCH,DIRECT'],'version':routing('GET')['version']})
assert not result['pending'] and not routing('GET')['pending']
assert before==(pid('trojan'),pid('trojan-web')), '保存即生效不能重启服务'
assert subprocess.check_output(['/usr/bin/trojan/trojan','-user-routing-outbound-capabilities'],text=True).strip()=='{"user_routing_outbounds":1}'

assert subprocess.check_output(['/usr/bin/trojan/trojan','-user-routing-reload-capabilities'],text=True).strip()=='{"user_routing_reload":1}'
print('普通用户热更新成功，管理端及内核进程 PID 未改变。')
print('迁移复用原管理及代理端口，不新增固定回落服务监听。')
print('迁移后原 HTTPS 入口仍提供管理界面和认证接口，证书验证通过。')
print('旧版接管后原管理员 JWT 和历史用户原密码可登录；历史流量、配额、到期日期及额外字段保持不变。')
PYHISTORY
