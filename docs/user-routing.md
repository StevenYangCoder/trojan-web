# 用户出站与路由设置

启动完整管理端并使用现有管理员或代理用户账号登录后，在用户管理对应行点击“编辑 → 出站与路由”，即可配置该用户的出口和规则。原版前端源码已合并到 `frontend/`，支持独立部署或构建后嵌入 Go 程序，详见 `docs/deployment.md`。

页面使用原版 Vue 3 和 Element Plus 组件，构建产物可由 Go embed 一起打包，不依赖运行时公共 CDN。对普通用户只显示自己的配置；管理员可以选择要管理的代理账号。

## 使用流程

1. 添加节点时只需填写名称、服务器、端口和可选的上游账号密码，无需选择协议。点击弹窗里的“保存并生效”，服务端自动识别并立即热更新当前用户，不再单独点击页面“保存设置”或“热更新”。只有确认 SOCKS5 落地支持 UDP ASSOCIATE 时才勾选 UDP。
2. 添加、删除、重排规则，或选择默认出口后自动保存并生效。直接编辑 Clash 文本时，完成输入并移出文本框后提交，避免每次按键都打断连接。
3. 每次成功修改只断开当前用户旧 TCP、Mux 子流和 UDP 会话，其他用户保持不变。协议识别失败、校验失败、版本冲突或热更新失败时报告错误并保留原配置。
4. 新增节点不会自动改变默认出口。只有匹配该节点的规则或默认出口会使用它；没有节点或自定义规则时使用 `MATCH,DIRECT`。

自动识别通过真实的上游握手、认证及固定目标 CONNECT 完成，不根据端口猜测。多协议可用时按 SOCKS5、HTTPS、HTTP 的顺序选择第一个可用协议。识别后的具体协议会显示在节点列表中，保存为明确的 `socks5`、`https` 或 `http`；后续业务连接不重复探测。HTTP/HTTPS 节点仅支持 TCP，管理端会关闭其 UDP 标记。HTTPS 表示先使用 TLS 连接上游代理，再执行 CONNECT，代理证书及主机名正常验证。

规则支持 `DOMAIN`、`DOMAIN-SUFFIX`、`DOMAIN-KEYWORD`、`IP-CIDR`、`IP-CIDR6`、`DST-PORT`、`NETWORK` 和 `MATCH`。这是 Clash 规则子集，不支持代理组、订阅、链式代理、RULE-SET、GEOIP 或 GEOSITE。默认策略可选择当前用户的节点、`DIRECT` 或 `REJECT`。

重命名节点会同步修改规则中的出口引用；仍被规则引用的节点不能直接删除。校验失败、网络错误或保存版本冲突时，节点表单会保留，运行配置保持原样，页面不会谎报保存成功。每用户最多 64 个节点、512 条规则。

## 内核要求与部署

需要安装本次修改后的 Trojan-Go 完整服务端内核，原版 Trojan 或未经修改的上游 Trojan-Go 不支持本功能。管理端会执行下列无副作用查询确认能力：

```sh
/usr/bin/trojan/trojan -user-routing-capabilities
# 预期输出：{"user_routing":1}
```

不支持热更新时页面禁止修改并提示升级内核。HTTP/HTTPS 出站需要二开内核 v0.3.0 或更新版本，管理端会额外查询 `-user-routing-outbound-capabilities` 并要求返回 `{"user_routing_outbounds":1}`。请先构建并部署支持用户路由的内核，再构建这个管理端；本次源码变更不会自动替换正在运行的程序或重启线上服务。

热更新通过配置文件旁的 `.routing.sock` 私有 Unix socket 完成，权限为 `600`，不开放新的网络端口。管理端和内核需使用同一路径，并有权访问该 socket。校验失败保留旧策略，无法热更新时明确报错，不回退到重启服务。首次升级到支持热更新的内核仍需要替换并重启一次程序，后续路由更新无需重启。

普通用户设置放在服务端 JSON 配置的 `web_user_routing` 字段，通过数据库用户 ID 隔离。这个字段由管理端使用，内核忽略。应用时根据最新数据库用户身份生成 `user_routing.web-user-<id>`，其中 `hash` 由服务端查询生成，前端不能提交该字段。应用仅替换当前用户的运行快照；用户密码变更后应用时绑定最新认证哈希。

同名节点在不同用户间独立。上游账号密码只发送给配置的落地代理，不写入客户端订阅或分享信息；路由用户标识不会添加到目标业务数据或 HTTP 头中。设置接口禁止跨用户访问并使用 `Cache-Control: no-store`。路由配置和上游密码不写入浏览器持久存储；登录沿用原前端的 JWT Bearer 机制。请通过已部署的 HTTPS 入口访问设置页。

服务端配置使用同目录临时文件原子替换，保留原文件权限。文件中含有上游凭据，应保持对运行用户必要且最小的读取权限。并发编辑同一用户时会返回 409，避免静默覆盖；不同用户的保存不会相互覆盖。

## 接口

接口沿用现有 JWT 登录。普通用户省略 `username`，管理员可以通过 `?username=alice` 选择代理账号。

| 方法与路径 | 用途 |
| --- | --- |
| `GET /trojan/user/routing/session` | 当前登录身份和内核能力 |
| `GET /trojan/user/routing/accounts` | 管理员查询账号名称，不包含密码 |
| `GET /trojan/user/routing` | 本用户的草稿、版本和待应用状态 |
| `POST /trojan/user/routing/commit` | 自动识别、保存并立即热更新本用户，页面使用此接口 |
| `PUT /trojan/user/routing` | 兼容旧版客户端的草稿接口，页面不再使用 |
| `POST /trojan/user/routing/validate` | 只检查，不保存、不连接上游 |
| `POST /trojan/user/routing/apply` | 兼容旧版客户端应用草稿，页面不再使用 |
| `POST /trojan/user/routing/test-proxy` | 自动识别并测试未保存节点的 HTTPS 连通性，不保存配置 |

`commit` 请求为 JSON，`version` 使用最近一次 GET 返回的版本：

```json
{
  "version": 0,
  "proxies": [
    {"name":"jp","type":"auto","server":"192.0.2.10","port":1080,"udp":true}
  ],
  "rules": ["DOMAIN-SUFFIX,example.com,jp", "MATCH,DIRECT"]
}
```

写入接口仅接受同源 JSON，不接受 `hash`、`username` 或其他不支持的字段。返回状态包含 400（格式错误）、403（越权）、409（版本冲突或内核不支持）、422（规则不合法）。保存与读取响应使用 `policy`、`version`、`pending`、`username` 字段。

独立登录页提交 `password_format: "plain"`，后端使用标准库转换成已有的 SHA224 认证格式；原前端默认提交哈希的登录方式仍兼容。原有账号管理、全量用户查询、流量管理、运行配置和服务控制接口新增管理员校验；公开注册入口只允许首次创建管理员，不能匿名重置已有管理员。

## 本地启动

macOS 或不使用 systemd 的本机环境可以设置以下变量，使用真实数据库和本地内核：

```sh
TROJAN_CONFIG=/path/to/local/config.json \
TROJAN_DATA_DIR=/path/to/local/data \
TROJAN_CORE_BIN=/path/to/trojan-go \
TROJAN_LOCAL_MODE=1 \
./trojan-web web --host 127.0.0.1 --port 8080
```

本地模式要求管理页面和内核都监听回环 IP。管理端直接启动并管理指定内核；应用规则通过私有 socket 热更新，不重启这个子进程，退出管理端时会回收它。不调用系统防火墙、systemd 或数据库定时维护任务。默认 Linux 安装方式不受影响。

## 验证

```sh
go test ./...
go test -race ./core ./web
npm --prefix frontend test
go build -o /tmp/trojan-web .
```

自动化测试使用临时配置和替代依赖，不连接真实 MySQL，也不会调用真实服务重启。上线前仍需在实际部署环境验证 MySQL 登录、内核安装位置、文件权限和 systemd 服务管理权限。

## 测试出站节点

在“添加出站节点”或“编辑出站节点”弹窗填写服务器、端口及可选上游凭据，点击“测试代理”。节点名称可以暂不填写，也不需要先保存。测试先自动识别 SOCKS5、HTTPS 或 HTTP，再由管理服务器经代理访问 `https://www.gstatic.com/generate_204`，要求 TLS 证书验证及 HTTP 204 成功。显示总耗时和失败环节，不验证 UDP，也不保证所有网站都能访问。测试不携带管理 JWT、Cookie 或 Trojan 用户身份，不保存节点，不改变路由。更改表单或关闭弹窗会取消当前结果，避免误用旧参数测试结论。
