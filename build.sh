#!/usr/bin/env bash
# 本地仅构建制品；推送版本标签后由 GitHub Actions 发布到当前仓库。
set -euo pipefail
cd "$(dirname "$0")"
exec bash scripts/build-release.sh "${1:?请提供发布版本号，例如 v0.2.1.20260413125912}"
