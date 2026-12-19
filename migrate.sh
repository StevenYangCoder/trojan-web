#!/usr/bin/env bash
# 接管 Jrohy 标准安装：保留 MySQL、管理员和证书，只替换已知程序与服务文件。
set -Eeuo pipefail
umask 077
MIG_APPLY=0
MIG_VERSION=''
MIG_SOURCE_CONFIG=''
MIG_SOURCE_DATA=''
MIG_LEGACY_WEB_PORT=''
MIG_LEGACY_WEB_HOST=''
MIG_FALLBACK_PORT=''
MIG_NEW_WEB_PORT=''
MIG_NEW_WEB_HOST=''
MIG_TEMP=''
MIG_INSTALL_ARGS=()
MIG_REPOSITORY=StevenYangCoder/trojan-web

# migration_die 在任何清理之前报告明确错误。
migration_die() { echo "迁移停止：$*" >&2; exit 1; }

# migration_usage 默认仅显示计划，显式 --apply 才清理旧文件。
migration_usage() {
    cat <<'HELP'
用法：bash migrate.sh [--plan|--apply] [选项]
默认只显示计划；保留原 MySQL 数据、管理账号、JWT 及 TLS 证书。
  --apply                    预检、备份、清理已知旧程序及服务，再调用 install.sh
  --old-config FILE          旧服务器配置；默认从服务检测或使用标准配置路径
  --old-data-dir DIR         旧管理数据；默认 /var/lib/trojan-manager
  --version TAG              固定新管理端版本
  --core-version TAG         固定二开内核版本
  --bind IP --port PORT      新管理端监听参数，默认沿用原管理监听地址和端口
  --mode bundled|api         新管理端部署模式
  --fallback-port PORT       内置回落页面端口，默认 18080
  -h, --help                 查看帮助
不会删除数据库、执行 DROP/ALTER 用户表、运行 Docker 删除命令或清理数据库目录。
HELP
}

# migration_parse 仅转交安装脚本支持的参数，不接受覆盖数据库或管理员的选项。
migration_parse() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --plan) MIG_APPLY=0; shift ;; --apply) MIG_APPLY=1; shift ;;
            --old-config|--old-data-dir|--version|--core-version|--bind|--port|--mode|--fallback-port)
                [[ $# -ge 2 && -n "$2" ]] || migration_die "$1 缺少值"
                case "$1" in
                    --old-config) MIG_SOURCE_CONFIG="$2" ;; --old-data-dir) MIG_SOURCE_DATA="$2" ;;
                    --version) MIG_VERSION="$2" ;;
                    --fallback-port) MIG_FALLBACK_PORT="$2"; MIG_INSTALL_ARGS+=("$1" "$2") ;;
                    --bind) MIG_NEW_WEB_HOST="$2"; MIG_INSTALL_ARGS+=("$1" "$2") ;;
                    --port) MIG_NEW_WEB_PORT="$2"; MIG_INSTALL_ARGS+=("$1" "$2") ;;
                    *) MIG_INSTALL_ARGS+=("$1" "$2") ;;
                esac
                shift 2 ;;
            -h|--help) migration_usage; exit 0 ;;
            *) migration_die "不支持参数：$1" ;;
        esac
    done
}

# migration_find_config 优先使用明确参数，其次读取正在使用的服务配置路径。
migration_find_config() {
    if [[ -n "$MIG_SOURCE_CONFIG" ]]; then return; fi
    local command_line=''
    if command -v systemctl >/dev/null 2>&1; then command_line="$(systemctl show trojan --property=ExecStart --value 2>/dev/null || true)"; fi
    MIG_SOURCE_CONFIG="$(printf '%s' "$command_line" | python3 -c 'import re,sys; paths=set(re.findall(r"(/[^\s;\"]+\.json)",sys.stdin.read())); sys.exit("无法唯一识别旧服务配置，请用 --old-config 指定") if len(paths)>1 else print(next(iter(paths)) if paths else "/usr/local/etc/trojan/config.json")')"
}

# migration_detect_web_port 只在旧管理服务确实运行且端口可识别时调整其回落依赖。
migration_detect_web_port() {
    local command_line='' details=''
    if command -v systemctl >/dev/null 2>&1; then
        command_line="$(systemctl show trojan-web --property=ExecStart --value 2>/dev/null || true)"
        details="$(printf '%s' "$command_line" | python3 -c 'import re,sys; command=sys.stdin.read(); port=re.search(r"(?:--port|-p)(?:=|\s+)?(\d+)",command); host=re.search(r"--host(?:=|\s+)([^\s;}]+)",command); print((host[1] if host else "0.0.0.0")+" "+(port[1] if port else "80") if re.search(r"trojan\s+web(?:\s|;|$)",command) else "")')"
        IFS=' ' read -r MIG_LEGACY_WEB_HOST MIG_LEGACY_WEB_PORT <<<"$details"
    fi
    [[ -n "$MIG_NEW_WEB_PORT" ]] || MIG_NEW_WEB_PORT="$MIG_LEGACY_WEB_PORT"
    [[ -n "$MIG_NEW_WEB_HOST" ]] || MIG_NEW_WEB_HOST="$MIG_LEGACY_WEB_HOST"
    if [[ -z "$MIG_FALLBACK_PORT" ]]; then
        MIG_FALLBACK_PORT="$(python3 -c 'import json,pathlib; p=pathlib.Path("/etc/trojan-web/install-state.json"); print(json.loads(p.read_text()).get("fallback_port",18080) if p.exists() else 18080)')"
    fi
}

# migration_config 只解析数据库位置并保存配置副本，密码不输出；仅兼容旧 db 键名。
migration_config() {
    python3 - "$MIG_SOURCE_CONFIG" "$MIG_TEMP/retained-config.json" "$MIG_LEGACY_WEB_PORT" "${MIG_NEW_WEB_PORT:-0}" "$MIG_LEGACY_WEB_HOST" <<'PY'
import json,pathlib,sys
source,target=map(pathlib.Path,sys.argv[1:3]);raw=source.read_bytes();config=json.loads(raw);changed=False
old_port=int(sys.argv[3]) if sys.argv[3] else 0;new_port=int(sys.argv[4]);old_host=sys.argv[5];remapped=False
if not 1<=new_port<=65535:raise SystemExit("无法识别原管理端口，请用 --bind 和 --port 指定原值；不会清理任何文件。")
def owned_by_old_management(host):
    if old_host=='0.0.0.0':return host=='127.0.0.1'
    if old_host=='::':return host in ('127.0.0.1','::1')
    return host==old_host and host in ('127.0.0.1','localhost','::1')
mysql=config.get('mysql',{})
name=mysql.get('database') or mysql.get('db')
if not mysql.get('enabled') or not name or not mysql.get('server_addr') or not mysql.get('username'):
    raise SystemExit('无法识别有效的原 MySQL 配置，未清理任何文件。')
if mysql.get('database') and mysql.get('db') and mysql['database']!=mysql['db']:
    raise SystemExit('mysql.database 与 mysql.db 指向不同数据库，请先确认。')
if not mysql.get('database'):
    mysql['database']=mysql.pop('db')
    changed=True
if new_port!=old_port and old_port and owned_by_old_management(config.get('remote_addr')) and config.get('remote_port')==old_port:
    config['remote_addr']='127.0.0.1';config['remote_port']=new_port;changed=True;remapped=True
ssl=config.get('ssl',{})
if new_port!=old_port and old_port and owned_by_old_management(ssl.get('fallback_addr',config.get('remote_addr'))) and ssl.get('fallback_port')==old_port:
    ssl['fallback_addr']='127.0.0.1';ssl['fallback_port']=new_port;changed=True;remapped=True
if remapped and config.get('local_port')==new_port:raise SystemExit('管理端口与原代理端口冲突，请通过 --port 指定其他端口。')
if changed:raw=(json.dumps(config,ensure_ascii=False,indent=2)+'\n').encode()
target.write_bytes(raw);target.chmod(0o600)
print(json.dumps({'保留的数据库':{'host':mysql['server_addr'],'port':mysql.get('server_port',3306),'database':name,'username':mysql['username']},
                  '保留的证书':config.get('ssl',{}).get('cert'),'保留的私钥':config.get('ssl',{}).get('key'),
                  '保留的代理端口':config.get('local_port'),'旧配置':str(source),'替换旧管理端回落目标':remapped,'新管理回落端口':new_port if remapped else None},ensure_ascii=False,indent=2))
PY
}

# migration_download 只通过校验证书的 HTTPS 下载二开仓库制品。
migration_download() {
    curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 10 --max-time 300 --retry 2 "$1" -o "$2"
}

# migration_load_installer 验证 Release 中的 install.sh 后才加载其安装与回滚函数。
migration_load_installer() {
    local endpoint="https://api.github.com/repos/$MIG_REPOSITORY/releases?per_page=30"
    if [[ -n "$MIG_VERSION" ]]; then
        [[ "$MIG_VERSION" =~ ^v[0-9][A-Za-z0-9._-]*$ ]] || migration_die '版本号格式无效'
        endpoint="https://api.github.com/repos/$MIG_REPOSITORY/releases/tags/$MIG_VERSION"
    fi
    migration_download "$endpoint" "$MIG_TEMP/release.json"
    MIG_VERSION="$(python3 - "$MIG_TEMP/release.json" <<'PY'
import json,re,sys
releases=json.load(open(sys.argv[1]));releases=[releases] if isinstance(releases,dict) else releases
for release in releases:
    names={a['name'] for a in release.get('assets',[]) if a.get('state')=='uploaded'}
    tag=release.get('tag_name','')
    if not release.get('draft') and {'migrate.sh','install.sh','SHA256SUMS'}<=names and re.fullmatch(r'v[0-9][A-Za-z0-9._-]*',tag):print(tag);break
else:raise SystemExit('没有带旧版迁移支持的二开 Release，未清理任何文件。')
PY
)"
    migration_download "https://github.com/$MIG_REPOSITORY/releases/download/$MIG_VERSION/SHA256SUMS" "$MIG_TEMP/SHA256SUMS"
    migration_download "https://github.com/$MIG_REPOSITORY/releases/download/$MIG_VERSION/install.sh" "$MIG_TEMP/install.sh"
    python3 - "$MIG_TEMP" <<'PY'
import hashlib,pathlib,re,sys
root=pathlib.Path(sys.argv[1]);rows=[]
for line in (root/'SHA256SUMS').read_text().splitlines():
    m=re.fullmatch(r'([0-9a-fA-F]{64}) [ *]install\.sh',line)
    if m:rows.append(m[1].lower())
if len(rows)!=1 or hashlib.sha256((root/'install.sh').read_bytes()).hexdigest()!=rows[0]:raise SystemExit('install.sh 校验失败，未清理任何文件。')
PY
    bash -n "$MIG_TEMP/install.sh"
    source "$MIG_TEMP/install.sh"
    # 加载后仍统一使用迁移脚本的 HTTPS 下载策略。
    download() { migration_download "$@"; }
}

# migration_restore_dropins 在恢复旧服务前归还原有覆盖配置。
migration_restore_dropins() {
    local name directory
    for name in trojan trojan-web trojan-fallback; do
        directory="$(dirname "$CORE_UNIT")/$name.service.d"
        if [[ -d "$BACKUP/dropins/$name" ]]; then
            mkdir -p "$(dirname "$directory")"
            cp -a "$BACKUP/dropins/$name" "$directory"
        fi
    done
}

# migration_cleanup 失败时恢复旧程序、管理员、配置和服务；MySQL 始终不做清理。
migration_cleanup() {
    local status=$?
    trap - EXIT INT TERM
    set +e
    if [[ "$status" != 0 && "${TRANSACTION:-0}" == 1 ]]; then
        migration_restore_dropins
        rollback
    elif [[ "$status" != 0 && "${SERVICES_STOPPED:-0}" == 1 ]]; then restore_services; fi
    [[ -z "$MIG_TEMP" ]] || rm -rf "$MIG_TEMP"
    exit "$status"
}

# migration_clean_old_files 使用固定白名单移走旧程序和服务，不包含配置、账号或数据库目录。
migration_clean_old_files() {
    local variable path name directory
    mkdir -p "$BACKUP/removed" "$BACKUP/dropins"
    for variable in MANAGER_BIN CORE_BIN INSTALLER_FILE STATE_FILE WEB_UNIT CORE_UNIT FALLBACK_UNIT; do
        path="${!variable}"
        if [[ -e "$path" || -L "$path" ]]; then mv "$path" "$BACKUP/removed/$variable"; fi
    done
    for name in trojan trojan-web trojan-fallback; do
        directory="$(dirname "$CORE_UNIT")/$name.service.d"
        if [[ -d "$directory" ]]; then mv "$directory" "$BACKUP/dropins/$name"; fi
    done
}

# migration_execute 调用已验证的安装脚本并继承独占锁，防止并行更新插入清理间隙。
migration_execute() {
    local arguments=(update --no-fallback --version "$MIG_VERSION" --bind "$WEB_BIND" --port "$WEB_PORT" --mode "$WEB_MODE" --fallback-port "$FALLBACK_PORT")
    if [[ ${#MIG_INSTALL_ARGS[@]} -gt 0 ]]; then arguments+=("${MIG_INSTALL_ARGS[@]}"); fi
    TROJAN_INSTALL_LOCK_INHERITED=1 bash "$MIG_TEMP/install.sh" "${arguments[@]}"
}

# migration_apply 在只读预检成功后备份和清理，再把原配置交给新安装流程。
migration_apply() {
    systemctl is-active --quiet trojan-web 2>/dev/null && WAS_WEB_ACTIVE=1 || true
    systemctl is-active --quiet trojan 2>/dev/null && WAS_CORE_ACTIVE=1 || true
    systemctl is-active --quiet trojan-fallback 2>/dev/null && WAS_FALLBACK_ACTIVE=1 || true
    systemctl is-enabled --quiet trojan-web 2>/dev/null && WAS_WEB_ENABLED=1 || true
    systemctl is-enabled --quiet trojan 2>/dev/null && WAS_CORE_ENABLED=1 || true
    systemctl is-enabled --quiet trojan-fallback 2>/dev/null && WAS_FALLBACK_ENABLED=1 || true
    SERVICES_STOPPED=1
    if [[ "$WAS_WEB_ACTIVE" == 1 || -f "$WEB_UNIT" ]]; then systemctl stop trojan-web; fi
    if [[ "$WAS_CORE_ACTIVE" == 1 || -f "$CORE_UNIT" ]]; then systemctl stop trojan; fi
    if [[ "$WAS_FALLBACK_ACTIVE" == 1 || -f "$FALLBACK_UNIT" ]]; then systemctl stop trojan-fallback; fi
    backup_files
    migration_clean_old_files
    mkdir -p "$(dirname "$CONFIG_FILE")" "$(dirname "$DATA_DIR")"
    install -m 600 "$MIG_TEMP/retained-config.json" "$CONFIG_FILE.next.$$"
    mv -f "$CONFIG_FILE.next.$$" "$CONFIG_FILE"
    if [[ "$MIG_SOURCE_DATA" != "$DATA_DIR" ]]; then cp -a "$MIG_SOURCE_DATA" "$DATA_DIR"; fi
    systemctl daemon-reload
    migration_execute
    TRANSACTION=0
    SERVICES_STOPPED=0
    echo "旧版接管完成；MySQL 和管理账号沿用，旧程序备份：${BACKUP}"
}

# migration_main 默认只显示计划；数据库、证书和数据目录不明确时禁止清理。
migration_main() {
    migration_parse "$@"
    command -v python3 >/dev/null 2>&1 || migration_die '需要先安装 python3 才能安全识别原数据库'
    MIG_TEMP="$(mktemp -d)"
    trap migration_cleanup EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
    migration_find_config
    [[ -n "$MIG_SOURCE_DATA" ]] || MIG_SOURCE_DATA=/var/lib/trojan-manager
    MIG_SOURCE_DATA="$(python3 -c 'import pathlib,sys;print(pathlib.Path(sys.argv[1]).resolve())' "$MIG_SOURCE_DATA")"
    [[ -f "$MIG_SOURCE_CONFIG" ]] || migration_die '找不到旧服务器配置，请提供 --old-config'
    [[ -d "$MIG_SOURCE_DATA" ]] || migration_die '找不到旧管理数据，请提供 --old-data-dir'
    [[ -f "$MIG_SOURCE_DATA/CURRENT" ]] || migration_die '目录不是可识别的 LevelDB 管理数据，拒绝清理旧安装'
    migration_detect_web_port
    migration_config
    echo "保留的管理员和 JWT 目录：${MIG_SOURCE_DATA}"
    echo '清理范围：旧管理程序、旧内核、安装器、版本状态及 trojan/trojan-web 的服务定义和覆盖配置。'
    echo "管理监听沿用：${MIG_NEW_WEB_HOST}:${MIG_NEW_WEB_PORT}；不新增 8080/18080 端口。"
    echo '保留范围：整个 MySQL 数据库、原 users 记录、管理员、JWT、TLS 证书及原配置内容。'
    if [[ "$MIG_APPLY" == 0 ]]; then echo '当前仅显示计划；添加 --apply 才会备份并接管。'; return; fi
    [[ "$(uname -s)" == Linux && "$(id -u)" == 0 && -d /run/systemd/system ]] || migration_die '接管需要 root 权限及 Linux systemd'
    migration_load_installer
    install_dependencies
    set_paths
    [[ "$MIG_SOURCE_DATA" == "$DATA_DIR" || ! -e "$DATA_DIR" ]] || migration_die '标准管理数据目录已有另一份数据，拒绝覆盖'
    if [[ ${#MIG_INSTALL_ARGS[@]} -gt 0 ]]; then parse_args update --no-fallback "${MIG_INSTALL_ARGS[@]}"; else parse_args update --no-fallback; fi
    WEB_PORT="$MIG_NEW_WEB_PORT"
    WEB_BIND="$MIG_NEW_WEB_HOST"
    FALLBACK_PORT="$MIG_FALLBACK_PORT"
    load_settings
    python3 - "$MIG_TEMP/retained-config.json" "$WEB_BIND" "$WEB_MODE" "$MIG_NEW_WEB_PORT" <<'PYENTRY'
import json,sys
config=json.load(open(sys.argv[1]));port=int(sys.argv[4])
management_fallback=config.get('remote_addr')=='127.0.0.1' and config.get('remote_port')==port
management_fallback=management_fallback or (config.get('ssl',{}).get('fallback_addr')=='127.0.0.1' and config.get('ssl',{}).get('fallback_port')==port)
if management_fallback and (sys.argv[2] not in ('127.0.0.1','0.0.0.0') or sys.argv[3]!='bundled'):
    raise SystemExit('原 HTTPS 管理入口依赖本机 HTTP 管理后台；请使用 bundled 模式及 IPv4 本机监听，或先单独配置反向代理。未清理旧服务。')
PYENTRY
    TASK_TEMP="$MIG_TEMP/preflight"; mkdir -p "$TASK_TEMP"
    mkdir -p /run/lock
    exec 9>/run/lock/trojan-web-install.lock
    flock -n 9 || migration_die '另一个安装或迁移任务正在运行'
    local architecture asset binary=trojan
    case "$(uname -m)" in x86_64) architecture=amd64 ;; aarch64|arm64) architecture=arm64 ;; *) migration_die '不支持此架构' ;; esac
    asset="trojan-web-linux-$architecture.tar.gz"
    if [[ "$WEB_MODE" == api ]]; then asset="trojan-web-api-linux-$architecture.tar.gz"; binary=trojan-api; fi
    download_verified "$WEB_REPOSITORY" "$MIG_VERSION" "$asset" "$TASK_TEMP/manager.tar.gz"
    extract_binary "$TASK_TEMP/manager.tar.gz" tar "$binary" "$TASK_TEMP/manager"
    TROJAN_CONFIG="$MIG_TEMP/retained-config.json" "$TASK_TEMP/manager" init --check
    migration_apply
}

if [[ "${BASH_SOURCE[0]:-$0}" == "$0" ]]; then migration_main "$@"; fi
