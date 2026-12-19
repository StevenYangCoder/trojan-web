import test from 'node:test'
import assert from 'node:assert/strict'
import { createTrafficPoller, trafficPollingOptions, trafficPollingSeconds } from '../src/utils/traffic-polling.mjs'

const flush = async () => { await Promise.resolve(); await Promise.resolve() }

test('默认 15 秒，切换后旧频率不再触发，停止后没有新请求', async t => {
    t.mock.timers.enable({ apis: ['setTimeout'] })
    let requests = 0
    const poller = createTrafficPoller(async () => { requests++ })
    t.after(() => poller.stop())
    poller.start()
    t.mock.timers.tick(14999); await flush(); assert.equal(requests, 0)
    t.mock.timers.tick(1); await flush(); assert.equal(requests, 1)
    poller.start(5)
    t.mock.timers.tick(5000); await flush(); assert.equal(requests, 2)
    poller.start(60)
    t.mock.timers.tick(59999); await flush(); assert.equal(requests, 2)
    t.mock.timers.tick(1); await flush(); assert.equal(requests, 3)
    poller.stop()
    t.mock.timers.tick(120000); await flush(); assert.equal(requests, 3)
})

test('慢请求不重叠，处理中切换频率并离开页面不会复活定时器', async t => {
    t.mock.timers.enable({ apis: ['setTimeout'] })
    let requests = 0, release
    const poller = createTrafficPoller(() => { requests++; return new Promise(resolve => { release = resolve }) })
    t.after(() => poller.stop())
    poller.start(5)
    t.mock.timers.tick(5000); await flush(); assert.equal(requests, 1)
    poller.start(10)
    t.mock.timers.tick(30000); await flush(); assert.equal(requests, 1)
    poller.stop(); release(); await flush()
    t.mock.timers.tick(120000); await flush(); assert.equal(requests, 1)
})

test('请求失败后下一周期仍会重试，频率只接受指定五种值', async t => {
    t.mock.timers.enable({ apis: ['setTimeout'] })
    assert.deepEqual(trafficPollingOptions, [5, 10, 15, 30, 60])
    for (const value of [null, undefined, '', 'bad', 0, 20, -5]) assert.equal(trafficPollingSeconds(value), 15)
    let requests = 0
    const poller = createTrafficPoller(async () => { requests++; throw new Error('temporary') })
    t.after(() => poller.stop())
    poller.start('30')
    t.mock.timers.tick(30000); await flush(); assert.equal(requests, 1)
    t.mock.timers.tick(30000); await flush(); assert.equal(requests, 2)
})
