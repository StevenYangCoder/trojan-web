import { readdir, readFile } from 'node:fs/promises'
import { join } from 'node:path'

// 只允许公开登录入口及其脚本和样式，防止异步分块或源码映射被误发布。
const root = 'dist'
const html = await readFile(join(root, 'index.html'), 'utf8')
const forbidden = /["'`]admin["'`]|trojan|clash|socks5|shadowsocks|出站路由|流量详情|\/common\/version|sourceMappingURL/i
for (const name of await readdir(root)) {
    if (!['index.html', 'static'].includes(name)) throw new Error('公开目录包含非预期文件')
}
if (forbidden.test(html)) throw new Error('登录入口包含内部标识')
for (const file of await readdir(join(root, 'static'))) {
    if (!/^index-[\w-]+\.(js|css)$/.test(file) || !html.includes('static/' + file)
        || forbidden.test(await readFile(join(root, 'static', file), 'utf8'))) {
        throw new Error('公开资源检查失败 ' + file)
    }
}
