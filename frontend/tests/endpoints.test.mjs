import test from 'node:test'
import assert from 'node:assert/strict'
import { resolveAPIURL } from '../src/utils/endpoints.mjs'

test('同源反向代理下的 API、订阅和导出使用同一前缀', () => {
  assert.equal(resolveAPIURL('/api', '/auth/login', 'https://panel.example'), 'https://panel.example/api/auth/login')
  assert.equal(resolveAPIURL('/api/', '/trojan/user/subscribe', 'https://panel.example'), 'https://panel.example/api/trojan/user/subscribe')
})
test('独立域名部署时保留配置的 API 前缀', () => {
  assert.equal(resolveAPIURL('https://api.example/api/', '/trojan/export', 'https://panel.example'), 'https://api.example/api/trojan/export')
  assert.equal(resolveAPIURL('https://api.example', '/trojan/import', 'https://panel.example'), 'https://api.example/trojan/import')
})
