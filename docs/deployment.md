# 前后端源码与部署

服务器的一键安装、更新和回滚见 [一键安装文档](installation.md)。

`frontend/` 是 Jrohy/trojan-web 的原版 Vue 3 + Element Plus 前端，已合入本项目。上游默认分支本次最新提交为 `b42847e61f92d4fcafa63e450069bd0f2009f9b4`（2023-09-24），见 `frontend/UPSTREAM.md`。Go 管理后端仍在项目根目录，两者共用已有数据库和账号。管理内核固定为 `trojan-go`，忽略历史类型设置，安装与更新均使用 trojan-go；前端和命令行不提供类型切换，旧切换接口返回 403。

出站路由入口位于用户管理每一行的“编辑 → 出站路由”，打开时直接选择该用户；侧栏不再单独列出此项。设置页使用用户管理下的 `/#/user/routing?username=用户名` 地址，旧 `/#/routing` 地址自动跳转并保留所选用户，并提供返回用户管理入口。原用户管理、仪表盘和 Trojan 管理页面保留。普通用户只能访问本人的用户资料及路由设置；仪表盘、内核管理、全量账号操作仍需管理员权限。

## 一起打包部署

要求 Node.js 22、npm 和符合 go.mod 要求的 Go 工具链。

```sh
make build
./build/trojan web --host 127.0.0.1 --port 8080
```

`make build` 使用锁文件安装前端依赖，运行 Vite 构建，将公开登录页和受保护的控制台分别同步至 `web/templates`，再执行 `go build -tags webui`。产出的单个 Go 可执行文件包含全部前端资源，部署时不需要 Node 或前端源码。访问 `/` 即为原版管理界面。

所有运行时依赖随构建产物提供，前端不再从公共 CDN 加载 Vue、Element Plus 等脚本。构建产物、node_modules、web/templates 和 build 目录不纳入版本控制。修改前端后需重新 `make build`。

`bash build.sh <版本号>` 构建 Linux AMD64/ARM64 的内嵌版、纯后端版和独立前端压缩包，输出到 `build/release`，并生成 SHA256SUMS。制品还包含 `install.sh`，脚本仅构建，不上传。推送 `v*` 标签后由 GitHub Actions 测试、构建并发布到当前仓库的 Releases；只发布二进制制品，不发布原上游 Docker 镜像。

## 匿名访问和升级

未登录时只公开通用登录页和首次初始化所需的资源。自定义标题在登录后显示。控制台脚本和样式经登录验证后加载，响应禁止缓存。有效的订阅凭据可独立获取协议配置，请按密码保管订阅链接。不能撤回访问者此前已下载的文件。

升级时请同时更新前后端，使用干净的静态目录替换旧目录，清除反向代理和 CDN 中的旧资源。只公开 `frontend/dist/`，禁止公开 `frontend/private-dist/`、`web/templates/`、源码目录和 Vite 开发服务。不要在公开域名、路径、响应头或错误页使用产品名。启用 HTTPS，禁止缓存 API 响应。若已设置内容安全策略，当前登录加载器需要允许受信任的脚本使用 `blob:` 模块和页面内样式。

## 前后端分离部署

分离部署版在构建时使用 Node 生成受保护的控制台资源，运行时只需 Go 可执行文件。

```sh
make backend
TROJAN_WEB_API_ONLY=1 ./build/trojan-api web --host 127.0.0.1 --port 8080
```

前端独立构建：

```sh
cd frontend
npm ci --ignore-scripts
npm run build
```

将 `frontend/dist/` 的内容发布到 Nginx、静态站点或其他 Web 服务器。默认接口地址为同源 `/api`，推荐由前端 Web 服务器反向代理到 Go 后端；示例见 `deploy/nginx.conf.example`，包含 WebSocket 升级配置。域名和 TLS 证书按实际环境配置。

Go 后端同时支持 `/api/auth/...`、`/api/trojan/...`、`/api/common/...` 和原有无 `/api` 前缀的接口。`TROJAN_WEB_API_ONLY=1` 关闭静态界面路由，不改变接口鉴权。

### 前后端使用不同域名

构建前端时指定真实接口地址：

```sh
VITE_API_BASE_URL=https://api.example.com/api npm run build
```

后端显式允许前端来源：

```sh
TROJAN_WEB_API_ONLY=1 \
TROJAN_WEB_ORIGINS=https://panel.example.com \
./build/trojan-api web --host 127.0.0.1 --port 8080
```

多个可信来源用逗号分隔，必须包含协议、主机和实际端口，不支持 `*`。来源校验同样适用于规则写入和 WebSocket。前端沿用上游的 JWT 保存方式，跨域接口使用 Authorization Bearer，不依赖第三方 Cookie。未配置来源白名单时，默认只允许同源浏览器请求。

接口基础地址由统一模块处理，覆盖登录、普通 API、路由配置、日志 WebSocket、导入、导出和订阅链接。若日志 WebSocket 使用独立域名，可设置 `VITE_WS_BASE_URL=wss://logs.example.com/api`。

## 本地分离开发

后端先按 `docs/user-routing.md` 中的本地运行方式启动，再运行：

```sh
cd frontend
VITE_DEV_PROXY_TARGET=http://127.0.0.1:8080 npm run dev
```

访问 `http://127.0.0.1:5173`。后端需设置 `TROJAN_WEB_ORIGINS=http://127.0.0.1:5173`，以允许浏览器 Origin 经开发代理转发。Vite 只监听本机，不会自动打开外部地址。

配置示例见 `frontend/.env.example`。`VITE_*` 变量属于公开的构建配置，不能放数据库密码、JWT 密钥或其他服务端凭据。数据库地址及账号仍只放在后端配置中。

## 检查

```sh
go test -race ./...
npm --prefix frontend test
npm --prefix frontend run build:embedded
go test -tags webui ./...
```

默认 `go build` 只提供数据 API，不能配合新版登录页加载控制台。`privateui` 仅嵌入受保护的管理资源，`webui` 同时嵌入公开登录页。旧 `/routing` 地址在捆绑模式中跳转到 `/#/user/routing`。

## 二开内核来源

管理端仅支持 `StevenYangCoder/trojan-go` 二开内核。默认从该仓库的 GitHub Releases 下载当前架构的发行包（`trojan-go-linux-amd64.zip` 或 `trojan-go-linux-armv8.zip`），不会回退到上游。未发布本次二开代码的发行包时，请先构建并安装本地产物：

```sh
# 在你的 trojan-go 项目中构建服务器对应架构的 Linux 内核
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/trojan-go-custom .
# 在部署服务器上，使用 trojan-web 管理程序安装上传的产物
sudo TROJAN_CORE_SOURCE=/path/to/trojan-go-custom ./build/trojan update
```

`TROJAN_CORE_SOURCE` 是安装来源文件，`TROJAN_CORE_BIN` 是管理和运行的内核路径，默认后者为 `/usr/bin/trojan/trojan`。自定义目标路径时，安装命令和管理服务需使用同一配置。

安装前先调用 `-user-routing-capabilities`，要求返回 `{"user_routing":1}`，校验失败时保留原文件且不重启服务。已有服务端 JSON 配置不会被更新覆盖。所有管理端部署方式在启动时也会校验内核能力，拒绝不支持该能力的内核。

`TROJAN_LOCAL_MODE=1` 使用已指定的本地二开内核，网页“更新”会返回明确错误；本地开发应编译并替换 `TROJAN_CORE_BIN` 对应文件。生产服务的安装和更新仍需要服务器上的相应权限。

出站路由支持单用户热更新，要求二开内核 `v0.1.0-user-routing.2` 或更新版本。通过配置旁权限为 0600 的 Unix socket 更新，不新增监听端口。热更新立即断开当前用户的旧连接，其他用户不受影响。旧内核首次升级需要重启一次；缺少热更新能力时页面会提示升级，不会自动重启服务。

从 v0.3.0 起，节点和规则修改通过单个 commit 接口自动保存并生效，页面不再提供全局保存及热更新按钮。出站自动识别 SOCKS5、HTTPS、HTTP，多协议可用时优先 SOCKS5；HTTP/HTTPS 的实际转发要求同版二开内核。

## 公开首页内容

管理员通过“系统设置 → 首页设置”编辑公开标题和文字板块。旧的自定义标题自动沿用。公开标题、启用的板块标题与正文无需登录即可读取，请勿填写敏感信息或不希望公开的服务标识。板块按保存顺序展示，隐藏板块不在匿名接口中返回。正文支持 HTML、内联 CSS 和 style 标签，点击“保存并生效”后使用真实首页入口预览未保存草稿，可切换中英文、深浅色和桌面/手机尺寸检查，确认后保存。HTML 经 DOMPurify 清理后在独立沙箱文档中显示，禁用脚本、事件属性、表单和外部样式加载。纯文本仍保留换行。外部图片支持 HTTPS 和 data URL；每个 HTML 板块高度最多 2400px，超出后在板块内部滚动。保存后访客刷新首页即可看到更新。

首页设置支持中文和英文内容，分别维护公开标题、板块标题和正文。访客语言选择同时决定公开内容的展示版本。缺少翻译时逐项回退到另一语言，旧的标题和正文保留在中文字段中，不自动翻译。

多个公开板块在桌面上按“首个板块与登录框并排、后续板块占满内容区域”的方式显示；手机上先显示登录框，再按顺序显示所有板块。HTML 可使用响应式宽度，避免固定像素宽度。
