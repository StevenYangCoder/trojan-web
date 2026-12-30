# trojan
![](https://img.shields.io/github/v/release/Jrohy/trojan.svg) 
![](https://img.shields.io/docker/pulls/jrohy/trojan.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/Jrohy/trojan)](https://goreportcard.com/report/github.com/Jrohy/trojan)
[![Downloads](https://img.shields.io/github/downloads/Jrohy/trojan/total.svg)](https://img.shields.io/github/downloads/Jrohy/trojan/total.svg)
[![License](https://img.shields.io/badge/license-GPL%20V3-blue.svg?longCache=true)](https://www.gnu.org/licenses/gpl-3.0.en.html)


trojan多用户管理部署程序

## 功能
- 在线web页面和命令行两种方式管理trojan多用户
- 启动 / 停止 / 重启 trojan 服务端
- 支持流量统计和流量限制
- 命令行模式管理, 支持命令补全
- 集成acme.sh证书申请
- 生成客户端配置文件
- 在线实时查看trojan日志
- 固定使用支持用户路由的二开 trojan-go 内核
- 支持trojan://分享链接和二维码分享(仅限web页面)
- 支持转化为clash订阅地址并导入到[clash_for_windows](https://github.com/Fndroid/clash_for_windows_pkg/releases)(仅限web页面)
- 限制用户使用期限
- 每用户自动识别 SOCKS5 / HTTP / HTTPS 出站与 Clash 风格路由设置，入口位于用户管理的“编辑 → 出站路由”，支持修改即生效的单用户热更新和代理连接测试（[使用说明](docs/user-routing.md)）

## 安装方式

一键安装，再次执行自动更新：

```sh
curl -fsSL https://raw.githubusercontent.com/StevenYangCoder/trojan-web/main/install.sh | sudo bash
```

旧 Jrohy 安装请先使用 [旧版迁移脚本](docs/migration.md)，保留原 MySQL 和管理账号后接管。

首次填写现有 MySQL、TLS 证书和管理员密码；安装后可用 `sudo trojan updateWeb` 更新。默认管理地址为 `127.0.0.1:8080`。脚本参数、无人值守部署和回滚说明见 [一键安装文档](docs/installation.md)。

本二开版本使用 [StevenYangCoder/trojan-go](https://github.com/StevenYangCoder/trojan-go) 内核及本仓库构建的管理端，请从各自 Releases 下载制品。原上游的一键安装脚本和 Docker 镜像不适用于本版本。

- `trojan-web-linux-*.tar.gz`：含前端的一体化管理程序。
- `trojan-web-api-linux-*.tar.gz`：分离部署后端，包含登录后加载的管理资源。
- `trojan-web-frontend.tar.gz`：独立部署的公开登录入口。

源码构建及二开内核安装步骤见 [部署说明](docs/deployment.md)。

## 运行截图
![avatar](asset/1.png)
![avatar](asset/2.png)

## 命令行
```
Usage:
  trojan [flags]
  trojan [command]

Available Commands:
  add           添加用户
  clean         清空指定用户流量
  completion    自动命令补全(支持bash和zsh)
  del           删除用户
  help          Help about any command
  info          用户信息列表
  log           查看trojan日志
  port          修改trojan端口
  restart       重启trojan
  start         启动trojan
  status        查看trojan状态
  stop          停止trojan
  tls           证书安装
  update        更新trojan
  updateWeb     更新trojan管理程序
  version       显示版本号
  import [path] 导入sql文件
  export [path] 导出sql文件
  web           以web方式启动

Flags:
  -h, --help   help for trojan
```

## 注意
安装完trojan后强烈建议开启BBR等加速: [one_click_script](https://github.com/jinwyp/one_click_script)  

## Thanks
感谢JetBrains提供的免费GoLand  
[![avatar](asset/jetbrains.svg)](https://jb.gg/OpenSource)

## 本仓库的前后端构建

原版 Vue 前端位于 `frontend/`。`make build` 构建包含前端的完整程序，`make backend` 构建分离部署后端，只有登录后的请求可以加载控制台资源。分离部署、API 地址、WebSocket 和本地开发见 [部署说明](docs/deployment.md)。

正式 Tag 与版本使用 `v主版本.次版本.修订号`，dev 仅使用独立预发布标签，详见[版本约定](docs/versioning.md)。

后续开发、修复、合入和发版遵循[项目 Gitflow 技能](.agents/skills/project-gitflow/SKILL.md)。

所有 AI 在合入 dev/main 或打 Tag、发版前，必须按 [AGENTS.md](AGENTS.md) 报告本次方案并等待用户确认。

## 分钟流量统计

用户详情、小时/天预汇总归档、全局保存天数和升级说明见 [分钟流量统计](docs/traffic-statistics.md)。
