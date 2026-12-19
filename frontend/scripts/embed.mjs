import { cp, mkdir, readFile, rename, rm } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const source = fileURLToPath(new URL('../dist/', import.meta.url))
const target = fileURLToPath(new URL('../../web/templates/', import.meta.url))
const staged = `${target.replace(/\/$/, '')}.building`
await readFile(`${source}/index.html`)
await rm(staged, { recursive: true, force: true })
await mkdir(staged, { recursive: true })
await cp(source, staged, { recursive: true })
await cp(fileURLToPath(new URL('../private-dist/', import.meta.url)), staged + '/private', { recursive: true })
await rm(target, { recursive: true, force: true })
await rename(staged, target)
console.log('Vue 构建产物已写入 web/templates，可使用 go build -tags webui 打包。')
