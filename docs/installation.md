# 一键安装和更新

旧 Jrohy 安装的保留数据库接管流程见 [旧版迁移](migration.md)。

支持使用 systemd 的 Linux AMD64 / ARM64 服务器。管理端和内核均从 `StevenYangCoder` 的仓库 Releases 下载，默认选择最新完整正式版，支持手动选择符合规则的预发布制品，不会回退到上游。

## 一键安装

在服务器上执行：

```sh
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/main/install.sh | sudo bash
```

首次运行会提示输入：

- 已有 TLS 证书和私钥的绝对路径、代理域名及代理端口。
- 已存在的 MySQL 数据库地址、库名和账号密码。脚本不安装数据库，也不删除、重建数据库；首次初始化仅在表不存在时创建 `users` 表；已有表只做字段查询，不执行建表、改表或用户记录更新。
- 管理员 `admin` 的密码，至少 12 字节，不回显、不进入命令行参数或安装日志。

脚本先下载并校验管理端、内核和安装脚本的 SHA-256，再校验证书、MySQL 连接和内核的 `user_routing=1` 能力。全部通过后注册 `trojan-fallback.service`、`trojan.service` 和 `trojan-web.service` 并启动。

脚本同时启动仅监听 `127.0.0.1:18080` 的固定 HTTP 回落页面，确保全新服务器不依赖已有 Nginx；它只返回静态欢迎页，不提供管理接口。首次交互生成的代理配置会使用此回落目标。导入配置时沿用原 `remote_addr` / `remote_port`，需确保该目标可连接；如果目标是本机，可改为内置的 `127.0.0.1:18080`。

默认管理页面监听 `http://127.0.0.1:8080`，推荐使用已有 Nginx 提供 HTTPS 入口，代理配置见 `deploy/nginx.conf.example`。也可使用 SSH 转发查看：

```sh
ssh -L 8080:127.0.0.1:8080 root@服务器地址
```

然后在本机访问 `http://127.0.0.1:8080`。首次创建的是管理账号，代理用户在用户管理中添加。

## 一键更新

重复执行安装命令会自动检测已有配置并更新；也可显式执行：

```sh
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/main/install.sh | sudo bash -s -- update
```

通过本脚本安装后，也可以使用服务器上已校验并保存的更新脚本：

```sh
sudo trojan updateWeb
```

更新同时覆盖管理端、内核和更新脚本，保留服务器 JSON、MySQL 数据、管理员密码、JWT 密钥、每用户路由及自定义服务环境变量。监听地址、端口和前后端部署模式沿用上次安装设置。更新会短暂停止代理及管理服务，中断现有连接。

所有下载和预检均在停止服务之前完成。替换后检查管理接口与代理监听端口；如果失败，会自动恢复旧二进制、脚本、服务文件、配置、LevelDB 和原先的服务状态。首次安装失败时，新文件移入备份目录，避免残留已启用服务。脚本不会回滚或删除 MySQL 数据。

## 无人值守安装

准备服务器 JSON（与原内核配置格式相同，必须启用 MySQL，并指定有效的 TLS 证书）及仅 root 可读的管理员密码文件：

```sh
sudo chmod 600 /root/server.json /root/trojan-admin-password
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/main/install.sh -o /tmp/trojan-web-install.sh
sudo bash /tmp/trojan-web-install.sh install \
  --config /root/server.json \
  --admin-password-file /root/trojan-admin-password \
  --non-interactive
```

密码文件只用于首次初始化；已有管理员不会重置。更新时不接受 `--config` 覆盖运行配置，以免误替换已有用户路由及数据库连接。

## 参数

```sh
# 固定管理端和内核的发行版本
sudo bash install.sh update --version v1.0.0 --core-version v1.0.0

# 独立前端部署时安装纯 API 后端
sudo bash install.sh --mode api --config /root/server.json --admin-password-file /root/trojan-admin-password --non-interactive

# 首次安装若 18080 已被占用，可指定本机回落端口
# 使用导入配置时需同步确认 remote_addr / remote_port
sudo bash install.sh install --fallback-port 18081

# 指定监听 IP 和端口；必须与现有反向代理配置一致
sudo bash install.sh update --bind 127.0.0.1 --port 8081

# 只下载并校验制品，不修改配置或服务
sudo bash install.sh check

# 只部署文件，不启动原先停止的服务
sudo bash install.sh update --no-start
```

`--no-fallback` 用于迁移旧服务：不新增固定回落监听，后续更新沿用该设置。旧版接管默认自动使用原管理地址和端口，详见迁移文档。

`--no-start` 会恢复安装前已有服务的启用和运行状态；首次安装时保留为未启用、未启动。若原先两个服务都运行，仍执行更新后的健康检查。

脚本自动安装缺失的 `curl`、`python3`、`tar`、`unzip`、`coreutils` 和 `util-linux` 依赖，支持 apt、dnf 和 yum。不修改现有防火墙规则或自动申请证书；服务启动仍沿用管理程序既有的端口处理逻辑。

从旧安装迁移且尚无 `install-state.json` 时，监听地址和端口使用本脚本默认值；请显式传入原来使用的 `--bind`、`--port`、`--mode`。

## 文件和排查

| 内容 | 路径 |
|---|---|
| 管理程序 | `/usr/local/bin/trojan` |
| 内核 | `/usr/bin/trojan/trojan` |
| 更新脚本 | `/usr/local/lib/trojan-web/install.sh` |
| 代理、MySQL、路由配置 | `/usr/local/etc/trojan/config.json` |
| 管理账号和 JWT | `/var/lib/trojan-manager` |
| 服务环境配置 | `/etc/trojan-web/service.env` |
| 安装版本、端口和模式 | `/etc/trojan-web/install-state.json` |
| 更新前完整快照 | `/var/backups/trojan-web/<时间戳.随机后缀>` |

备份目录权限为 `700`，包含数据库连接配置等私有数据；安装/更新成功并通过健康检查后自动保留最近 3 次备份（包含本次），删除更早的脚本备份。更新失败或未执行健康检查时不清理。清理失败只记录警告，不回滚已成功的更新。更新期间使用独占锁防止同时替换程序。

```sh
systemctl status trojan-fallback trojan trojan-web
journalctl -u trojan-fallback -u trojan -u trojan-web -n 100 --no-pager
```

手动初始化命令 `trojan init --check` 只验证证书、数据库连接和历史用户必需字段，不写入管理员或表。`trojan init --admin-password-stdin` 用于安装时初始化，不覆盖已有管理员。

## 版本选择与页面更新

版本格式及版本选择规则见[版本约定](versioning.md)。自动更新按数值版本选择最新完整正式版，旧版安装脚本直接取列表第一项的问题已修复。更新日志中的“准备管理端”和成功提示会显示最终版本；也可查看 `/etc/trojan-web/install-state.json`。

新增或编辑出站的弹窗底部提供“测试代理”按钮，无需先保存节点。更新成功后重新加载页面；若为前后端分离部署，还需要部署同版 `trojan-web-frontend.tar.gz` 的内容，仅更新 API 后端不会替换独立前端。整包部署则随管理端一并更新。

### 手动选择预发布版

```bash
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/main/install.sh | sudo bash -s -- update --select-version
```

管理端和内核分别展示可安装版本，回车默认最新完整正式版；仅展示高于该正式版的完整 dev 预发布版，隐藏旧预发布、草稿及缺件版本。显式 `--version TAG --core-version TAG` 仍可指定已知历史版本回滚；`--select-version` 不能与 `--non-interactive` 一起使用。
