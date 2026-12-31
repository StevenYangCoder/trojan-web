import test from 'node:test'
import assert from 'node:assert/strict'
import { loginParameters } from '../src/utils/login-parameters.mjs'

test('首次初始化只提交密码，由后端确定账号', () => {
    const fields = new Map([['username', 'ignored']])
    const body = loginParameters(fields, 'password-hash', true)
    assert.deepEqual([...body], [['password', 'password-hash']])
})
test('登录保留实际输入，空用户名不使用固定账号', () => {
    assert.equal(loginParameters(new Map([['username', 'alice']]), 'hash', false).get('username'), 'alice')
    assert.equal(loginParameters(new Map(), 'hash', false).get('username'), '')
})
