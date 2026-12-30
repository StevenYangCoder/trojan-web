#!/usr/bin/env bash
# 构建管理端的内嵌版、纯后端版及独立前端，不执行上传。
set -euo pipefail
version="${1:?用法: bash scripts/build-release.sh v0.2.0}"
python3 "$(dirname "$0")/validate-release-version.py" "$version" >/dev/null
build_date="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
cd "$(dirname "$0")/.."
commit="$(git rev-parse HEAD)"
output="$PWD/build/release"
mkdir -p "$output"
npm --prefix frontend ci --ignore-scripts --no-audit --no-fund
npm --prefix frontend test
npm --prefix frontend run build:embedded
python3 -m unittest discover -s tests -p 'test_*.py' -v
go test ./...
go test -tags webui ./...
for arch in amd64 arm64; do
    for variant in bundled api; do
        name="trojan-web-linux-$arch"
        binary=trojan
        tags=webui
        if [[ "$variant" == api ]]; then
            name="trojan-web-api-linux-$arch"
            binary=trojan-api
            tags=''
        fi
        stage="$output/$name"
        mkdir -p "$stage"
        CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -tags "$tags" -trimpath \
            -ldflags="-s -w -X trojan/trojan.MVersion=$version -X trojan/trojan.BuildDate=$build_date -X trojan/trojan.GitVersion=$commit" \
            -o "$stage/$binary" .
        cp install.sh "$stage/install.sh"
        cp migrate.sh "$stage/migrate.sh"
        cp docs/migration.md "$stage/MIGRATION.md"
        cp docs/installation.md "$stage/INSTALLATION.md"
        cp docs/deployment.md "$stage/DEPLOYMENT.md"
        cp docs/versioning.md "$stage/VERSIONING.md"
        cp CHANGELOG.md "$stage/CHANGELOG.md"
    cp docs/traffic-statistics.md "$stage/TRAFFIC_STATISTICS.md"
        cp docs/user-routing.md "$stage/USER_ROUTING.md"
        tar -czf "$output/$name.tar.gz" -C "$stage" .
    done
done
tar -czf "$output/trojan-web-frontend.tar.gz" -C frontend/dist .
cp install.sh "$output/install.sh"
cp migrate.sh "$output/migrate.sh"
python3 - "$output" <<'PY'
import hashlib,pathlib,sys
output=pathlib.Path(sys.argv[1])
(output/'SHA256SUMS').write_text(''.join(f'{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n' for p in sorted([*output.glob('trojan-web-*.tar.gz'),output/'install.sh',output/'migrate.sh'])))
PY
cat > "$output/RELEASE_NOTES.md" <<NOTES
二开 trojan-web 用户出站与路由管理版本。

版本：$version
构建时间（UTC）：$build_date
源码提交：$commit

首个正式版。完整版本说明见 CHANGELOG.md；源代码基于 main 分支发布。

- trojan-web-linux-*.tar.gz：已嵌入完整 Vue 前端，运行 trojan web。
- trojan-web-api-linux-*.tar.gz：纯后端，运行 TROJAN_WEB_API_ONLY=1 ./trojan-api web。
- trojan-web-frontend.tar.gz：可独立部署的 Vue 前端。
- 管理内核固定为 StevenYangCoder/trojan-go，要求 user_routing=1。
- 出站与路由入口：用户管理 → 编辑 → 出站与路由，新增/编辑弹窗包含“测试代理”。
- 节点和规则修改后自动保存并热更新：立即关闭当前用户旧连接，其他用户不受影响。
- 自动识别 SOCKS5、HTTPS、HTTP 出站，多协议可用时优先 SOCKS5。
- 修复自动更新取到旧版的问题：按 Release 发布时间选择最新完整制品。
- migrate.sh：识别并沿用旧 MySQL、管理账号和证书，只清理旧程序与服务后调用 install.sh。
- install.sh：一键安装/更新脚本，首次连接现有 MySQL 和 TLS 证书，更新保留配置。
- SHA256SUMS 提供全部制品的 SHA-256 校验值。
NOTES
