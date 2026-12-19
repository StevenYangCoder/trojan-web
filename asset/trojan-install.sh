#!/bin/bash
# 安装来源固定为本项目的二开内核，禁止回退到原版发行包。
set -euo pipefail
CORE_REPOSITORY="StevenYangCoder/trojan-go"
INSTALL_VERSION=""
CHECK_ONLY=0
while [[ $# -gt 0 ]]; do
    case "$1" in
        -v|--version) [[ $# -ge 2 ]] || { echo '缺少版本号' >&2; exit 1; }; INSTALL_VERSION="$2"; shift 2 ;;
        --check) CHECK_ONLY=1; shift ;;
        -g|--go) shift ;;
        *) echo "不支持的参数: $1" >&2; exit 1 ;;
    esac
done
if [[ -n "$INSTALL_VERSION" && ! "$INSTALL_VERSION" =~ ^v?[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
    echo '版本号格式无效' >&2; exit 1
fi
if [[ "$CHECK_ONLY" == 0 && $(id -u) != 0 ]]; then
    echo '安装需要 root 权限。' >&2; exit 1
fi
NAME=trojan
INSTALLPREFIX="/usr/bin/$NAME"
SYSTEMDPREFIX=/etc/systemd/system
BINARYPATH="${TROJAN_CORE_BIN:-$INSTALLPREFIX/$NAME}"
CONFIGPATH="${TROJAN_CONFIG:-/usr/local/etc/$NAME/config.json}"
SYSTEMDPATH="$SYSTEMDPREFIX/$NAME.service"
if [[ "$BINARYPATH" != /* || "$CONFIGPATH" != /* || "$BINARYPATH" == *[[:space:]]* || "$CONFIGPATH" == *[[:space:]]* ]]; then
    echo '部署路径必须为不含空白的绝对路径。' >&2; exit 1
fi
task_tmp="$(mktemp -d)"
trap 'rm -rf "$task_tmp"' EXIT
candidate="${TROJAN_CORE_SOURCE:-}"
if [[ -z "$candidate" ]]; then
    case "$(uname -m)" in
        x86_64) archive="trojan-go-linux-amd64.zip" ;;
        aarch64|arm64) archive="trojan-go-linux-armv8.zip" ;;
        *) echo '不支持此架构。' >&2; exit 1 ;;
    esac
    if [[ -n "$INSTALL_VERSION" ]]; then
        tag="v${INSTALL_VERSION#v}"
    else
        # 此仓库的构建流程发布预发行版，因此查询 releases 列表。
        metadata=$(curl -fsSL --connect-timeout 10 --max-time 30 "https://api.github.com/repos/$CORE_REPOSITORY/releases?per_page=20")
        tag=$(printf '%s' "$metadata" | grep '"tag_name"' | head -n 1 | cut -d '"' -f 4) || true
    fi
    if [[ -z "${tag:-}" || ! "$tag" =~ ^v?[A-Za-z0-9][A-Za-z0-9._-]*$ ]]; then
        echo "未找到 $CORE_REPOSITORY 可用发行版，请发布二开内核或设置 TROJAN_CORE_SOURCE。" >&2; exit 1
    fi
    echo "下载二开内核 $CORE_REPOSITORY $tag ..."
    curl -fL --connect-timeout 10 --max-time 180 -o "$task_tmp/core.zip" "https://github.com/$CORE_REPOSITORY/releases/download/$tag/$archive"
    unzip -q "$task_tmp/core.zip" -d "$task_tmp/core"
    candidate="$task_tmp/core/trojan-go"
    chmod u+x "$candidate"
fi
if [[ ! -f "$candidate" || ! -x "$candidate" ]]; then
    echo '二开内核文件不存在或不可执行。' >&2; exit 1
fi
# 验证后才允许覆盖内核；不支持用户路由的上游版本不会被安装。
capabilities=$("$candidate" -user-routing-capabilities) || { echo '内核能力查询失败。' >&2; exit 1; }
if [[ $(printf '%s' "$capabilities" | tr -d '[:space:]') != '{"user_routing":1}' ]]; then
    echo '需要支持 user_routing=1 的二开 trojan-go，拒绝安装原版或不兼容内核。' >&2; exit 1
fi
if [[ "$CHECK_ONLY" == 1 ]]; then
    echo '二开内核能力校验通过。'; exit 0
fi
mkdir -p "$(dirname "$BINARYPATH")" "$(dirname "$CONFIGPATH")"
# 使用同目录替换，避免安装失败时留下不完整的运行文件。
install -m755 "$candidate" "$BINARYPATH.next.$$"
mv -f "$BINARYPATH.next.$$" "$BINARYPATH"
echo Installing $NAME server config to $CONFIGPATH...
if [[ ! -f "$CONFIGPATH" ]]; then
    cat > "$CONFIGPATH" << EOF
{
    "run_type": "server",
    "local_addr": "0.0.0.0",
    "local_port": 443,
    "remote_addr": "127.0.0.1",
    "remote_port": 80,
    "password": [
        "password1",
        "password2"
    ],
    "log_level": 1,
    "ssl": {
        "cert": "/path/to/certificate.crt",
        "key": "/path/to/private.key",
        "key_password": "",
        "cipher": "ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-RSA-CHACHA20-POLY1305:DHE-RSA-AES128-GCM-SHA256:DHE-RSA-AES256-GCM-SHA384",
        "cipher_tls13": "TLS_AES_128_GCM_SHA256:TLS_CHACHA20_POLY1305_SHA256:TLS_AES_256_GCM_SHA384",
        "prefer_server_cipher": true,
        "alpn": [
            "http/1.1"
        ],
        "alpn_port_override": {
            "h2": 81
        },
        "reuse_session": true,
        "session_ticket": false,
        "session_timeout": 600,
        "plain_http_response": "",
        "curves": "",
        "dhparam": ""
    },
    "tcp": {
        "prefer_ipv4": false,
        "no_delay": true,
        "keep_alive": true,
        "reuse_port": false,
        "fast_open": false,
        "fast_open_qlen": 20
    },
    "mysql": {
        "enabled": false,
        "server_addr": "127.0.0.1",
        "server_port": 3306,
        "database": "trojan",
        "username": "trojan",
        "password": "",
        "key": "",
        "cert": "",
        "ca": ""
    }
}
EOF
else
    echo Skipping installing $NAME server config...
fi

if [[ -d "$SYSTEMDPREFIX" ]]; then
    echo Installing $NAME systemd service to $SYSTEMDPATH...
    NAME="trojan-go"
    FLAG="-config"
    cat > "$SYSTEMDPATH" << EOF
[Unit]
Description=$NAME
After=network.target network-online.target nss-lookup.target mysql.service mariadb.service mysqld.service

[Service]
Type=simple
StandardError=journal
ExecStart=$BINARYPATH $FLAG $CONFIGPATH
ExecReload=/bin/kill -HUP \$MAINPID
Restart=on-failure
RestartSec=3s

[Install]
WantedBy=multi-user.target
EOF
    echo Reloading systemd daemon...
    systemctl daemon-reload
fi

echo '二开 trojan-go 内核安装完成。'
