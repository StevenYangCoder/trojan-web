# 从 Jrohy/trojan 接管旧安装

此脚本按已确认的范围工作：保留 MySQL 中的全部历史用户及管理账号，只清理旧程序、服务定义和安装状态，然后调用本仓库 `install.sh`。

## 查看识别结果

```sh
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/dev/migrate.sh | sudo bash
```

默认只显示原 MySQL 的地址、端口、数据库名和用户名，以及配置、证书和管理数据目录，不输出数据库密码，不停止服务或清理文件。

## 执行接管

```sh
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/dev/migrate.sh | sudo bash -s -- --apply
```

执行流程：

1. 从旧服务启动参数识别配置；未指定其他路径时使用 `/usr/local/etc/trojan/config.json`，管理员目录为 `/var/lib/trojan-manager`。
2. 下载并校验新管理端，使用原配置对 MySQL、历史 `users` 必需字段和 TLS 证书做只读预检。不兼容时在清理前停止，不自动调整历史表或用户。
3. 停止旧代理和管理服务，备份旧程序、配置、管理账号、JWT、服务文件及服务覆盖配置。
4. 将已知旧管理程序、内核、安装脚本、版本状态和服务定义移入备份。原 MySQL、数据目录、管理账号及证书保留。
5. 调用经 SHA-256 校验的 `install.sh`，直接使用原数据库和管理数据；失败时恢复旧安装。

原 MySQL 容器、MySQL 服务、数据库目录和数据卷不会被停止或删除。脚本不执行数据库删除、导入、用户重建或用户信息更新，也不触发旧版 `upgrade db`。

安装和迁移期间不会重置历史用户 ID、用户名、密码、密码展示信息、配额、流量或到期时间。服务继续运行后的正常流量统计和原有到期检查仍按既有规则工作。

证书继续使用原路径。可以继续使用 `sudo trojan tls` 维护证书；证书操作不需要修改历史 MySQL 用户。

## 参数与范围

```sh
# 指定非标准旧配置及管理员目录
sudo bash migrate.sh --apply --old-config /path/to/config.json --old-data-dir /path/to/trojan-manager

# 新管理页面指定监听地址和端口
sudo bash migrate.sh --apply --bind 127.0.0.1 --port 8080
```

迁移默认使用新管理端的 `127.0.0.1:8080`。若存在本二开安装状态，则沿用对应参数；如需保持旧版网页入口，请明确传入监听参数，并自行配置 HTTPS 入口。原代理的地址、代理端口、TLS 文件和 MySQL 连接来自保留的服务器配置。

旧 `mysql.db` 字段会在配置副本中映射为同名数据库的 `mysql.database`；两项同时存在且值不一致时停止迁移。其余配置字段保留。若旧管理端正在运行，且回落目标明确指向它的本机 HTTP 端口，会改接内置 `127.0.0.1:18080` 回落页，避免清理旧管理端后内核无法启动；这不改变代理端口、用户数据或证书。独立 Nginx 等其他回落目标保持原样。

历史表可以有额外列或不同列顺序，读取用户时使用明确字段名，无需为了适配新管理端调整原表。若必需字段缺失，脚本停止，保留旧服务和数据，交由你确认后处理。

备份位于 `/var/backups/trojan-web/<时间戳.随机后缀>`，权限为 `700`。这是旧程序、配置和本地管理数据的备份，不是 MySQL 的 SQL 导出；可按原数据库运维方式另行做数据库备份。执行接管会短暂断开现有代理连接。
