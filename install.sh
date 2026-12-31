#!/usr/bin/env bash
# 安装和更新本仓库管理端及内核，下载失败或健康检查失败时保留旧版本。
set -Eeuo pipefail
umask 077
WEB_REPOSITORY=StevenYangCoder/trojan-web
CORE_REPOSITORY=StevenYangCoder/trojan-go
TASK_TEMP=''
BACKUP=''
TRANSACTION=0
SERVICES_STOPPED=0
WAS_WEB_ACTIVE=0
WAS_CORE_ACTIVE=0
WAS_WEB_ENABLED=0
WAS_CORE_ENABLED=0
WAS_FALLBACK_ACTIVE=0
WAS_FALLBACK_ENABLED=0
ACTION=auto
WEB_VERSION=''
CORE_VERSION=''
CONFIG_SOURCE=''
PASSWORD_FILE=''
WEB_BIND=''
WEB_PORT=''
WEB_MODE=''
FALLBACK_PORT=''
FALLBACK_ENABLED=''
NON_INTERACTIVE=0
NO_START=0
SELECT_VERSION=0

# set_paths 为真实安装和隔离测试生成同一组路径，生产入口始终使用系统根目录。
set_paths() {
    local prefix="${1:-}"
    MANAGER_BIN="$prefix/usr/local/bin/trojan"
    CORE_BIN="$prefix/usr/bin/trojan/trojan"
    INSTALLER_FILE="$prefix/usr/local/lib/trojan-web/install.sh"
    CONFIG_FILE="$prefix/usr/local/etc/trojan/config.json"
    DATA_DIR="$prefix/var/lib/trojan-manager"
    STATE_DIR="$prefix/etc/trojan-web"
    ENV_FILE="$STATE_DIR/service.env"
    STATE_FILE="$STATE_DIR/install-state.json"
    BACKUP_ROOT="$prefix/var/backups/trojan-web"
    WEB_UNIT="$prefix/etc/systemd/system/trojan-web.service"
    CORE_UNIT="$prefix/etc/systemd/system/trojan.service"
    FALLBACK_UNIT="$prefix/etc/systemd/system/trojan-fallback.service"
}

# usage 展示一条命令安装和重复执行更新的用法。
usage() {
    cat <<'HELP'
用法：bash install.sh [install|update|check] [选项]
不指定操作时自动安装或更新。仅支持 Linux systemd，AMD64/ARM64。
  --version TAG                 管理端版本，默认最新完整正式版
  --core-version TAG            内核版本，默认最新完整正式版
  --config FILE                 首次安装导入现有服务器 JSON，不用于覆盖更新配置
  --admin-password-file FILE    首次管理员密码文件，必须仅当前用户可读
  --bind IP                     Web 监听 IP，首次默认 127.0.0.1
  --port PORT                   Web 端口，首次默认 8080
  --fallback-port PORT          本机固定回落页面端口，首次默认 18080
  --mode bundled|api            内嵌前端或纯后端，默认 bundled
  --select-version              交互选择：默认正式版，仅展示更新的完整预发布版
  --non-interactive             禁止提示，首次安装必须提供配置和管理员密码文件
  --no-fallback                  不新增固定回落服务，保留已有回落端口
  --no-start                    安装文件及服务但不启动，已有服务会恢复原启用状态
  -h, --help                    查看帮助
示例：bash install.sh
      bash install.sh update
      bash install.sh --config /root/server.json --admin-password-file /root/admin-password --non-interactive
HELP
}

# die 在修改服务前提供明确错误。
die() { echo "错误：$*" >&2; exit 1; }

# parse_args 拒绝拼写错误和缺失值，避免使用意外默认配置。
parse_args() {
    while [[ $# -gt 0 ]]; do
        case "$1" in
            install|update|check) [[ "$ACTION" == auto ]] || die '只能指定一个操作'; ACTION="$1"; shift ;;
            --version|--core-version|--config|--admin-password-file|--bind|--port|--mode|--fallback-port)
                [[ $# -ge 2 && -n "$2" ]] || die "$1 缺少值"
                case "$1" in
                    --version) WEB_VERSION="$2" ;; --core-version) CORE_VERSION="$2" ;;
                    --config) CONFIG_SOURCE="$2" ;; --admin-password-file) PASSWORD_FILE="$2" ;;
                    --bind) WEB_BIND="$2" ;; --port) WEB_PORT="$2" ;; --mode) WEB_MODE="$2" ;; --fallback-port) FALLBACK_PORT="$2" ;;
                esac
                shift 2 ;;
            --select-version) SELECT_VERSION=1; shift ;;
            --non-interactive) NON_INTERACTIVE=1; shift ;;
            --no-fallback) FALLBACK_ENABLED=false; shift ;;
            --no-start) NO_START=1; shift ;;
            -h|--help) usage; exit 0 ;;
            *) die "不支持的参数：$1" ;;
        esac
    done
}

# install_dependencies 仅在缺失依赖时使用发行版包管理器安装。
install_dependencies() {
    local missing=0 command_name
    for command_name in curl python3 tar unzip sha256sum flock timeout; do
        command -v "$command_name" >/dev/null 2>&1 || missing=1
    done
    [[ "$missing" == 1 ]] || return 0
    if command -v apt-get >/dev/null 2>&1; then
        apt-get update
        DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl python3 tar unzip coreutils util-linux
    elif command -v dnf >/dev/null 2>&1; then
        dnf install -y ca-certificates curl python3 tar unzip coreutils util-linux
    elif command -v yum >/dev/null 2>&1; then
        yum install -y ca-certificates curl python3 tar unzip coreutils util-linux
    else
        die '请先安装 curl、python3、tar、unzip、coreutils 和 util-linux'
    fi
}

# download 仅通过验证证书的 HTTPS 请求下载，HTTP 错误直接终止。
download() {
    curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' \
        --connect-timeout 10 --max-time 300 --retry 2 "$1" -o "$2"
}

# release_candidates 只从当前架构和模式所需制品完整的 Release 中选择，默认稳定版。
release_candidates() {
    local metadata="$1" name="$2" requested="$3" repository="$4" menu="${5:-0}"
    python3 - "$metadata" "$name" "$requested" "$repository" "$menu" <<'PYSELECT'
import json,re,sys
rows=json.load(open(sys.argv[1]))
if isinstance(rows,dict):rows=[rows]
required={sys.argv[2],'SHA256SUMS'}
if sys.argv[4].endswith('/trojan-web'):required.add('install.sh')
def complete(row):
    return not row.get('draft') and required<={a['name'] for a in row.get('assets',[]) if a.get('state')=='uploaded'}
def key(tag):
    match=re.fullmatch(r'v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-dev\.([1-9][0-9]*))?',tag)
    if not match:return None
    a,b,c,n=match.groups()
    return int(a),int(b),int(c),int(n is None),int(n or 0)
requested=sys.argv[3]
if requested:
    # 显式版本用于手动选择和历史回滚，仍要求精确匹配且制品齐全。
    if not any(r.get('tag_name')==requested and complete(r) for r in rows):
        raise SystemExit('指定版本不存在、仍为草稿或缺少安装制品，不会回退其他版本。')
    print(requested)
else:
    stable=[r for r in rows if complete(r) and not r.get('prerelease') and (key(r.get('tag_name','')) or (0,0,0,0,0))[3]==1]
    if not stable:raise SystemExit('未找到完整正式版，不自动安装预发布版；可使用 --version/--core-version 指定已知版本。')
    latest=max(stable,key=lambda r:(key(r['tag_name']),r.get('published_at') or ''))
    if sys.argv[5]!='1':print(latest['tag_name'])
    else:
        print(latest['tag_name']+'|正式版（默认）')
        previews=[r for r in rows if complete(r) and r.get('prerelease') and key(r.get('tag_name','')) is not None and key(r['tag_name'])[3]==0 and key(r['tag_name'])>key(latest['tag_name'])]
        for row in sorted(previews,key=lambda r:key(r['tag_name']),reverse=True):
            print(row['tag_name']+'|预发布版')
PYSELECT
}

# choose_release 展示经过筛选的版本列表，回车保留默认正式版。
choose_release() {
    local repository="$1" candidates="$2" tag label answer index=0
    local versions=()
    [[ "$NON_INTERACTIVE" == 0 ]] || die '--select-version 不能与 --non-interactive 同时使用'
    echo "请选择 $repository 版本：" >&2
    while IFS='|' read -r tag label; do
        versions[$index]="$tag"
        index=$((index+1))
        echo "  $index) $tag — $label" >&2
    done <<< "$candidates"
    prompt answer '版本编号' 1
    [[ "$answer" =~ ^[1-9][0-9]*$ && ${#answer} -le 5 ]] || die '版本编号无效'
    [[ "$answer" -le "$index" ]] || die '版本编号超出范围'
    printf '%s\n' "${versions[$((answer-1))]}"
}

# resolve_version 拉取完整 Release 列表，默认不考虑预发布；仅显式选择时显示合格候选。
resolve_version() {
    local repository="$1" requested="$2" name="$3" metadata page count candidates
    metadata="$TASK_TEMP/${repository##*/}-release.json"
    if [[ -n "$requested" ]]; then
        [[ "$requested" =~ ^v[0-9][A-Za-z0-9._-]*$ ]] || die '版本号格式无效'
        download "https://api.github.com/repos/$repository/releases/tags/$requested" "$metadata"
    else
        # 遍历分页，避免大量预发布占满首页而漏掉最新完整正式版。
        printf '[]\n' > "$metadata"
        page=1
        while :; do
            download "https://api.github.com/repos/$repository/releases?per_page=100&page=$page" "$metadata.page"
            count="$(python3 - "$metadata" "$metadata.page" <<'PYMERGE'
import json,pathlib,sys
path=pathlib.Path(sys.argv[1]);rows=json.loads(path.read_text());page=json.load(open(sys.argv[2]))
if not isinstance(page,list):raise SystemExit('Release 列表响应无效')
path.write_text(json.dumps(rows+page));print(len(page))
PYMERGE
)"
            [[ "$count" == 100 ]] || break
            page=$((page+1))
            [[ "$page" -le 100 ]] || die 'Release 数量过多，请显式指定版本'
        done
    fi
    candidates="$(release_candidates "$metadata" "$name" "$requested" "$repository" "$SELECT_VERSION")" || return $?
    if [[ "$SELECT_VERSION" == 1 && -z "$requested" ]]; then choose_release "$repository" "$candidates"; else printf '%s\n' "$candidates"; fi
}

# download_verified 在解压和执行前验证文件的 SHA-256，拒绝缺项或重复条目。
download_verified() {
    local repository="$1" version="$2" name="$3" target="$4" manifest="$4.SHA256SUMS"
    download "https://github.com/$repository/releases/download/$version/SHA256SUMS" "$manifest"
    download "https://github.com/$repository/releases/download/$version/$name" "$target"
    python3 - "$manifest" "$target" "$name" <<'PY'
import hashlib,pathlib,re,sys
rows=[]
for line in pathlib.Path(sys.argv[1]).read_text().splitlines():
    match=re.fullmatch(r'([0-9a-fA-F]{64}) [ *](.+)',line)
    if match and match[2]==sys.argv[3]:rows.append(match[1].lower())
if len(rows)!=1 or hashlib.sha256(pathlib.Path(sys.argv[2]).read_bytes()).hexdigest()!=rows[0]:
    raise SystemExit('制品 SHA-256 校验失败，尚未修改安装文件或服务。')
PY
}

# extract_binary 只读取指定普通文件，不解压归档内的路径或符号链接。
extract_binary() {
    python3 - "$1" "$2" "$3" "$4" <<'PY'
import pathlib,shutil,stat,sys,tarfile,zipfile
archive,kind,name,target=sys.argv[1:]
if kind=='zip':
    with zipfile.ZipFile(archive) as package:
        members=[m for m in package.infolist() if m.filename==name]
        if len(members)!=1 or members[0].is_dir() or stat.S_ISLNK(members[0].external_attr>>16) or members[0].file_size>256*1024*1024:
            raise SystemExit('内核归档中缺少唯一有效二进制文件')
        with package.open(members[0]) as source,open(target,'wb') as output:shutil.copyfileobj(source,output)
else:
    with tarfile.open(archive,'r:gz') as package:
        members=[m for m in package.getmembers() if m.name in (name,'./'+name)]
        if len(members)!=1 or not members[0].isfile() or members[0].size>256*1024*1024:
            raise SystemExit('管理端归档中缺少唯一有效二进制文件')
        with package.extractfile(members[0]) as source,open(target,'wb') as output:shutil.copyfileobj(source,output)
pathlib.Path(target).chmod(0o700)
PY
}

# read_setting 只解析本脚本的 JSON 状态文件，不执行服务环境文件中的内容。
read_setting() {
    python3 - "$STATE_FILE" "$1" "$2" <<'PY'
import json,pathlib,sys
p=pathlib.Path(sys.argv[1]);data=json.loads(p.read_text()) if p.exists() else {}
print(data.get(sys.argv[2],sys.argv[3]))
PY
}

# load_settings 保留更新前的监听地址、端口及部署模式。
load_settings() {
    [[ -n "$WEB_BIND" ]] || WEB_BIND="$(read_setting bind 127.0.0.1)"
    [[ -n "$WEB_PORT" ]] || WEB_PORT="$(read_setting port 8080)"
    [[ -n "$WEB_MODE" ]] || WEB_MODE="$(read_setting mode bundled)"
    [[ -n "$FALLBACK_PORT" ]] || FALLBACK_PORT="$(read_setting fallback_port 18080)"
    [[ -n "$FALLBACK_ENABLED" ]] || FALLBACK_ENABLED="$(read_setting fallback_enabled true)"
    case "$FALLBACK_ENABLED" in True|true|1) FALLBACK_ENABLED=true ;; False|false|0) FALLBACK_ENABLED=false ;; *) die '回落服务启用状态无效' ;; esac
    [[ "$WEB_MODE" == bundled || "$WEB_MODE" == api ]] || die '--mode 只能为 bundled 或 api'
    python3 - "$WEB_BIND" "$WEB_PORT" "$FALLBACK_PORT" <<'PY'
import ipaddress,sys
ipaddress.ip_address(sys.argv[1])
if any(not value.isdigit() or not 1<=int(value)<=65535 for value in sys.argv[2:]):raise SystemExit('端口应为 1–65535')
if sys.argv[2]==sys.argv[3]:raise SystemExit('管理端口和回落端口不能相同')
PY
}

# prompt 通过终端读取，支持 curl 管道安装且不会把密码显示到终端。
prompt() {
    local destination="$1" label="$2" default="${3:-}" secret="${4:-0}" value
    [[ "$NON_INTERACTIVE" == 0 && -r /dev/tty ]] || die '首次安装请提供 --config 和 --admin-password-file'
    printf '%s' "$label" >/dev/tty
    if [[ -n "$default" ]]; then printf ' [%s]' "$default" >/dev/tty; fi
    printf ': ' >/dev/tty
    if [[ "$secret" == 1 ]]; then IFS= read -r -s value </dev/tty; printf '\n' >/dev/tty
    else IFS= read -r value </dev/tty; fi
    printf -v "$destination" '%s' "${value:-$default}"
}

# prepare_config 在临时目录生成初始配置，更新时只读取已有文件。
prepare_config() {
    CANDIDATE_CONFIG="$TASK_TEMP/config.json"
    if [[ -f "$CONFIG_FILE" ]]; then
        [[ -z "$CONFIG_SOURCE" ]] || die '更新不会覆盖现有配置，请先单独审核配置变更'
        cp "$CONFIG_FILE" "$CANDIDATE_CONFIG"
        return
    fi
    [[ ! -e "$DATA_DIR" ]] || die '发现管理数据但服务器配置缺失，请恢复原配置后更新'
    if [[ -n "$CONFIG_SOURCE" ]]; then
        [[ -f "$CONFIG_SOURCE" ]] || die '指定的服务器配置不存在'
        cp "$CONFIG_SOURCE" "$CANDIDATE_CONFIG"
    else
        local db_host db_port db_name db_user db_password certificate private_key domain core_port
        prompt certificate '已有 TLS 证书绝对路径'
        prompt private_key '已有 TLS 私钥绝对路径'
        prompt domain '代理服务域名'
        prompt core_port '代理端口' 443
        prompt db_host 'MySQL 地址' 127.0.0.1
        prompt db_port 'MySQL 端口' 3306
        prompt db_name '已创建的 MySQL 数据库' trojan
        prompt db_user 'MySQL 用户名' trojan
        prompt db_password 'MySQL 密码' '' 1
        printf '%s\0' "$certificate" "$private_key" "$domain" "$core_port" "$db_host" "$db_port" "$db_name" "$db_user" "$db_password" "$FALLBACK_PORT" | \
            python3 -c 'import json,sys; v=sys.stdin.buffer.read().decode().split("\0"); config={"run_type":"server","local_addr":"0.0.0.0","local_port":int(v[3]),"remote_addr":"127.0.0.1","remote_port":int(v[9]),"password":[],"log_level":1,"ssl":{"cert":v[0],"key":v[1],"sni":v[2]},"mysql":{"enabled":True,"server_addr":v[4],"server_port":int(v[5]),"database":v[6],"username":v[7],"password":v[8]}}; open(sys.argv[1],"w").write(json.dumps(config,ensure_ascii=False,indent=2)+"\n")' "$CANDIDATE_CONFIG"
        unset db_password
    fi
    chmod 600 "$CANDIDATE_CONFIG"
}

# initialize_data 首次启动前创建管理员，更新时完全跳过现有 LevelDB 和 SQL 数据。
initialize_data() {
    [[ -f "$CONFIG_FILE" ]] && return 0
    local password confirmation
    if [[ -n "$PASSWORD_FILE" ]]; then
        password="$(python3 - "$PASSWORD_FILE" <<'PY'
import pathlib,stat,sys
p=pathlib.Path(sys.argv[1])
if p.stat().st_mode&0o077:raise SystemExit('管理员密码文件必须为 600 或 400 权限')
value=p.read_text().rstrip('\r\n')
if len(value.encode())<12 or '\n' in value or '\r' in value:raise SystemExit('管理员密码至少 12 字节且不能包含换行')
print(value,end='')
PY
)"
    else
        prompt password '设置管理员 admin 密码（至少 12 字节）' '' 1
        prompt confirmation '再次输入管理员密码' '' 1
        [[ "$password" == "$confirmation" ]] || die '两次密码不一致'
    fi
    mkdir -m 700 "$TASK_TEMP/initial-data"
    printf '%s\n' "$password" | TROJAN_CONFIG="$CANDIDATE_CONFIG" TROJAN_DATA_DIR="$TASK_TEMP/initial-data" \
        "$TASK_TEMP/manager" init --admin-password-stdin
    unset password confirmation
}

# backup_files 在服务停止后保存一致的配置、管理员、JWT 和可执行文件快照。
backup_files() {
    mkdir -p "$BACKUP_ROOT"
    BACKUP="$(mktemp -d "$BACKUP_ROOT/$(date -u +%Y%m%dT%H%M%SZ).XXXXXX")"
    local variable path
    for variable in MANAGER_BIN CORE_BIN INSTALLER_FILE CONFIG_FILE ENV_FILE STATE_FILE WEB_UNIT CORE_UNIT FALLBACK_UNIT; do
        path="${!variable}"
        if [[ -e "$path" || -L "$path" ]]; then cp -a "$path" "$BACKUP/$variable"; fi
    done
    if [[ -d "$DATA_DIR" ]]; then cp -a "$DATA_DIR" "$BACKUP/DATA_DIR"; fi
    TRANSACTION=1
}

# prune_backups 仅在事务成功且健康检查通过后保留最近三份有效备份，忽略其他文件和符号链接。
prune_backups() {
    python3 - "$BACKUP_ROOT" "$BACKUP" <<'PYTHON'
import pathlib,re,shutil,sys
root=pathlib.Path(sys.argv[1])
current=pathlib.Path(sys.argv[2])
pattern=re.compile(r"[0-9]{8}T[0-9]{6}Z\.[A-Za-z0-9]{6}")
backups=[p for p in root.iterdir() if pattern.fullmatch(p.name) and not p.is_symlink() and p.is_dir()]
backups.sort(key=lambda p:(p.name[:16],p.stat().st_mtime_ns,p.name),reverse=True)
keep={current,*[p for p in backups if p!=current][:2]}
for backup in backups:
    if backup not in keep:
        shutil.rmtree(backup)
        print("已清理旧备份："+str(backup))
PYTHON
}

# restore_services 恢复失败前服务的启用和运行状态，不启动原本停止的服务。
restore_services() {
    if [[ "$WAS_FALLBACK_ENABLED" == 1 ]]; then systemctl enable trojan-fallback >/dev/null 2>&1; else systemctl disable trojan-fallback >/dev/null 2>&1; fi
    if [[ "$WAS_FALLBACK_ACTIVE" == 1 ]]; then systemctl start trojan-fallback; fi
    if [[ "$WAS_CORE_ENABLED" == 1 ]]; then systemctl enable trojan >/dev/null 2>&1; else systemctl disable trojan >/dev/null 2>&1; fi
    if [[ "$WAS_WEB_ENABLED" == 1 ]]; then systemctl enable trojan-web >/dev/null 2>&1; else systemctl disable trojan-web >/dev/null 2>&1; fi
    if [[ "$WAS_CORE_ACTIVE" == 1 ]]; then systemctl start trojan; fi
    if [[ "$WAS_WEB_ACTIVE" == 1 ]]; then systemctl start trojan-web; fi
}

# rollback 将失败的新文件隔离到备份目录，并恢复更新前的完整状态。
rollback() {
    echo "安装或健康检查失败，正在恢复：$BACKUP" >&2
    systemctl stop trojan-web trojan trojan-fallback >/dev/null 2>&1 || true
    mkdir -p "$BACKUP/failed"
    local variable path
    for variable in MANAGER_BIN CORE_BIN INSTALLER_FILE CONFIG_FILE ENV_FILE STATE_FILE WEB_UNIT CORE_UNIT FALLBACK_UNIT; do
        path="${!variable}"
        if [[ -e "$path" || -L "$path" ]]; then mv "$path" "$BACKUP/failed/$variable"; fi
        if [[ -e "$BACKUP/$variable" || -L "$BACKUP/$variable" ]]; then
            mkdir -p "$(dirname "$path")"; cp -a "$BACKUP/$variable" "$path"
        fi
    done
    if [[ -e "$DATA_DIR" ]]; then mv "$DATA_DIR" "$BACKUP/failed/DATA_DIR"; fi
    if [[ -d "$BACKUP/DATA_DIR" ]]; then cp -a "$BACKUP/DATA_DIR" "$DATA_DIR"; fi
    systemctl daemon-reload
    restore_services
}

# cleanup 即使中途被中断也会回滚，失败时保留私有备份。
cleanup() {
    local status=$?
    trap - EXIT INT TERM
    set +e
    if [[ "$status" != 0 ]]; then
        if [[ "$TRANSACTION" == 1 ]]; then rollback
        elif [[ "$SERVICES_STOPPED" == 1 ]]; then restore_services; fi
    fi
    [[ -z "$TASK_TEMP" ]] || rm -rf "$TASK_TEMP"
    exit "$status"
}

# write_services 为回落、代理和管理服务固定配置路径，不引入上游安装脚本。
write_services() {
    local api_only=0 core_dependencies=trojan-web.service
    [[ "$WEB_MODE" != api ]] || api_only=1
    python3 - "$ENV_FILE" "$CONFIG_FILE" "$CORE_BIN" "$DATA_DIR" "$api_only" <<'PYENV'
import pathlib,sys
path=pathlib.Path(sys.argv[1])
managed=dict(zip(('TROJAN_CONFIG','TROJAN_CORE_BIN','TROJAN_DATA_DIR','TROJAN_WEB_API_ONLY'),sys.argv[2:]))
managed.update(TROJAN_LOCAL_MODE='0',GIN_MODE='release')
lines=path.read_text().splitlines() if path.exists() else []
kept=[line for line in lines if line.split('=',1)[0].strip() not in managed]
path.write_text('\n'.join(kept+[f'{key}={value}' for key,value in managed.items()])+'\n')
PYENV
    if [[ "$FALLBACK_ENABLED" == true ]]; then
        core_dependencies=trojan-fallback.service
    cat > "$FALLBACK_UNIT" <<UNIT
[Unit]
Description=Local Trojan HTTP fallback page
After=network-online.target
[Service]
Type=notify
TimeoutStartSec=15s
NotifyAccess=main
ExecStart=$MANAGER_BIN fallback --host 127.0.0.1 --port $FALLBACK_PORT
Restart=on-failure
RestartSec=3s
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
    fi
    cat > "$CORE_UNIT" <<UNIT
[Unit]
Description=Custom Trojan-Go proxy
After=network-online.target $core_dependencies
Wants=network-online.target $core_dependencies
[Service]
Type=simple
EnvironmentFile=$ENV_FILE
ExecStart=$CORE_BIN -config $CONFIG_FILE
Restart=on-failure
RestartSec=3s
KillSignal=SIGINT
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
    cat > "$WEB_UNIT" <<UNIT
[Unit]
Description=Custom Trojan web management
After=network-online.target
Wants=network-online.target
[Service]
Type=simple
EnvironmentFile=$ENV_FILE
ExecStart=$MANAGER_BIN web --host $WEB_BIND --port $WEB_PORT
Restart=on-failure
RestartSec=3s
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
    chmod 600 "$ENV_FILE"
    chmod 644 "$CORE_UNIT" "$WEB_UNIT"
    if [[ -f "$FALLBACK_UNIT" ]]; then chmod 644 "$FALLBACK_UNIT"; fi
}

# health_check 同时检查内核监听和带鉴权管理服务，失败会触发回滚。
health_check() {
    local attempt host
    host="$WEB_BIND"
    [[ "$host" != 0.0.0.0 ]] || host=127.0.0.1
    [[ "$host" != :: ]] || host=::1
    [[ "$host" != *:* ]] || host="[$host]"
    for attempt in {1..20}; do
        if { [[ "$FALLBACK_ENABLED" == false ]] || systemctl is-active --quiet trojan-fallback; } && systemctl is-active --quiet trojan && systemctl is-active --quiet trojan-web && \
            curl --noproxy '*' --fail --silent --max-time 2 "http://$host:$WEB_PORT/api/auth/check" >/dev/null && \
            python3 - "$CONFIG_FILE" 2>/dev/null <<'PY'
import json,socket,sys
c=json.load(open(sys.argv[1])); host=c.get('local_addr','0.0.0.0')
if host=='0.0.0.0':host='127.0.0.1'
if host=='::':host='::1'
with socket.create_connection((host,int(c['local_port'])),timeout=2):pass
PY
        then return 0; fi
        sleep 1
    done
    echo '服务未通过健康检查，请查看 journalctl -u trojan -u trojan-web。' >&2
    return 1
}

# apply_install 只在全部下载和预检完成后停止服务，并在失败时恢复原状态。
apply_install() {
    local health_verified=0
    systemctl is-active --quiet trojan-web 2>/dev/null && WAS_WEB_ACTIVE=1 || true
    systemctl is-active --quiet trojan 2>/dev/null && WAS_CORE_ACTIVE=1 || true
    systemctl is-enabled --quiet trojan-web 2>/dev/null && WAS_WEB_ENABLED=1 || true
    systemctl is-enabled --quiet trojan 2>/dev/null && WAS_CORE_ENABLED=1 || true
    systemctl is-active --quiet trojan-fallback 2>/dev/null && WAS_FALLBACK_ACTIVE=1 || true
    systemctl is-enabled --quiet trojan-fallback 2>/dev/null && WAS_FALLBACK_ENABLED=1 || true
    SERVICES_STOPPED=1
    if [[ "$WAS_WEB_ACTIVE" == 1 || -f "$WEB_UNIT" ]]; then systemctl stop trojan-web; fi
    if [[ "$WAS_CORE_ACTIVE" == 1 || -f "$CORE_UNIT" ]]; then systemctl stop trojan; fi
    if [[ "$WAS_FALLBACK_ACTIVE" == 1 || -f "$FALLBACK_UNIT" ]]; then systemctl stop trojan-fallback; fi
    backup_files
    mkdir -p "$(dirname "$MANAGER_BIN")" "$(dirname "$CORE_BIN")" "$(dirname "$CONFIG_FILE")" "$STATE_DIR" "$(dirname "$WEB_UNIT")" "$(dirname "$DATA_DIR")" "$(dirname "$INSTALLER_FILE")"
    install -m 755 "$TASK_TEMP/manager" "$MANAGER_BIN.next.$$"
    mv -f "$MANAGER_BIN.next.$$" "$MANAGER_BIN"
    install -m 755 "$TASK_TEMP/core" "$CORE_BIN.next.$$"
    mv -f "$CORE_BIN.next.$$" "$CORE_BIN"
    install -m 755 "$TASK_TEMP/installer" "$INSTALLER_FILE.next.$$"
    mv -f "$INSTALLER_FILE.next.$$" "$INSTALLER_FILE"
    if [[ ! -f "$CONFIG_FILE" ]]; then
        install -m 600 "$CANDIDATE_CONFIG" "$CONFIG_FILE"
        mv "$TASK_TEMP/initial-data" "$DATA_DIR"
    fi
    write_services
    systemctl daemon-reload
    if [[ "$NO_START" == 0 ]]; then
        systemctl reset-failed trojan trojan-web >/dev/null 2>&1 || true
        if [[ "$FALLBACK_ENABLED" == true ]]; then
            systemctl reset-failed trojan-fallback >/dev/null 2>&1 || true
            systemctl enable trojan-fallback
            systemctl start trojan-fallback
        elif [[ -f "$FALLBACK_UNIT" ]]; then systemctl disable trojan-fallback; fi
        systemctl enable trojan trojan-web
        systemctl start trojan-web
        systemctl start trojan
        health_check
        health_verified=1
    else
        # 离线更新仍恢复原本运行的服务，避免一次更新意外长期停服。
        restore_services
        if [[ "$WAS_WEB_ACTIVE" == 1 && "$WAS_CORE_ACTIVE" == 1 ]]; then health_check; health_verified=1; fi
    fi
    python3 - "$STATE_FILE" "$WEB_VERSION" "$CORE_VERSION" "$WEB_BIND" "$WEB_PORT" "$WEB_MODE" "$FALLBACK_PORT" "$FALLBACK_ENABLED" <<'PY'
import json,os,pathlib,sys
path=pathlib.Path(sys.argv[1]);temp=path.with_suffix('.next')
temp.write_text(json.dumps(dict(zip(('web_version','core_version','bind','port','mode','fallback_port','fallback_enabled'),sys.argv[2:])),indent=2)+'\n');os.replace(temp,path)
PY
    TRANSACTION=0
    SERVICES_STOPPED=0
    # 清理失败只记录警告，不撤销已成功更新的服务。
    if [[ "$health_verified" == 1 ]]; then
        prune_backups || echo "警告：旧备份清理失败，请检查 ${BACKUP_ROOT}。" >&2
    fi
    echo "安装/更新成功：管理端 ${WEB_VERSION}，内核 ${CORE_VERSION}"
    echo "管理地址：http://${WEB_BIND}:${WEB_PORT}；管理员：admin"
    echo "配置：${CONFIG_FILE}；完整备份：$BACKUP"
}

# main 串行完成下载、校验、初始化和可回滚部署。
main() {
    parse_args "$@"
    [[ "$SELECT_VERSION" == 0 || "$NON_INTERACTIVE" == 0 ]] || die '--select-version 不能与 --non-interactive 同时使用'
    [[ "$(uname -s)" == Linux ]] || die '仅支持 Linux systemd 服务器'
    [[ "$(id -u)" == 0 ]] || die '请使用 root 或 sudo 运行'
    command -v systemctl >/dev/null 2>&1 || die '需要 systemd'
    [[ -d /run/systemd/system ]] || die '当前系统未运行 systemd'
    install_dependencies
    set_paths
    mkdir -p /run/lock
    if [[ "${TROJAN_INSTALL_LOCK_INHERITED:-0}" == 1 ]]; then
        [[ "$(readlink /proc/$$/fd/9)" == /run/lock/trojan-web-install.lock ]] || die '继承的安装锁无效'
    else
        exec 9>/run/lock/trojan-web-install.lock
    fi
    flock -n 9 || die '另一个安装/更新任务正在运行'
    TASK_TEMP="$(mktemp -d)"
    trap cleanup EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
    if [[ "$ACTION" == auto || "$ACTION" == install ]]; then
        if [[ -f "$CONFIG_FILE" ]]; then ACTION=update; else ACTION=install; fi
    fi
    [[ "$ACTION" != update || -f "$CONFIG_FILE" ]] || die '尚未安装，请先执行 install'
    load_settings
    local architecture core_arch web_asset core_asset binary
    case "$(uname -m)" in
        x86_64) architecture=amd64; core_arch=amd64 ;;
        aarch64|arm64) architecture=arm64; core_arch=armv8 ;;
        *) die '仅支持 AMD64 和 ARM64' ;;
    esac
    web_asset="trojan-web-linux-$architecture.tar.gz"; binary=trojan
    if [[ "$WEB_MODE" == api ]]; then web_asset="trojan-web-api-linux-$architecture.tar.gz"; binary=trojan-api; fi
    core_asset="trojan-go-linux-$core_arch.zip"
    WEB_VERSION="$(resolve_version "$WEB_REPOSITORY" "$WEB_VERSION" "$web_asset")"
    CORE_VERSION="$(resolve_version "$CORE_REPOSITORY" "$CORE_VERSION" "$core_asset")"
    echo "准备管理端 $WEB_VERSION 和内核 $CORE_VERSION ..."
    download_verified "$WEB_REPOSITORY" "$WEB_VERSION" "$web_asset" "$TASK_TEMP/web.tar.gz"
    download_verified "$WEB_REPOSITORY" "$WEB_VERSION" install.sh "$TASK_TEMP/installer"
    bash -n "$TASK_TEMP/installer"
    download_verified "$CORE_REPOSITORY" "$CORE_VERSION" "$core_asset" "$TASK_TEMP/core.zip"
    extract_binary "$TASK_TEMP/web.tar.gz" tar "$binary" "$TASK_TEMP/manager"
    extract_binary "$TASK_TEMP/core.zip" zip trojan-go "$TASK_TEMP/core"
    [[ "$(timeout 5 "$TASK_TEMP/core" -user-routing-capabilities)" == '{"user_routing":1}' ]] || die '下载的内核不支持用户路由'
    "$TASK_TEMP/manager" init --help >/dev/null || die '管理端版本过旧，缺少安装初始化命令'
    if [[ "$ACTION" == check ]]; then echo '制品下载、SHA-256、架构运行和能力检查通过，未修改服务。'; return; fi
    prepare_config
    if [[ -f "$CONFIG_FILE" ]]; then
        TROJAN_CONFIG="$CANDIDATE_CONFIG" "$TASK_TEMP/manager" init --check
    else
        TROJAN_CONFIG="$CANDIDATE_CONFIG" "$TASK_TEMP/manager" init --check --allow-empty-database
    fi
    initialize_data
    apply_install
}

if [[ "${BASH_SOURCE[0]:-$0}" == "$0" ]]; then main "$@"; fi
