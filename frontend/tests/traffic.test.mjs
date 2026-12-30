import test from 'node:test'
import assert from 'node:assert/strict'
import { formatTrafficBytes, chartSeries, trafficPaths, trafficTime } from '../src/utils/traffic.mjs'

test('流量大整数精度与北京时间', () => {
  assert.equal(formatTrafficBytes('1152921504606846975'), '1023.99 PiB')
  assert.equal(formatTrafficBytes('1025'), '1.00 KiB')
  assert.match(trafficTime(0), /08:00/)
})
test('图表只补齐已采集区间，原始稀疏数据保持不变', () => {
  const source = { collection_started_at: 120, effective_from: 120, to: 300, grain_seconds: 60, points: [{ start: 180, upload_bytes: '42', download_bytes: '0' }] }
  assert.deepEqual(chartSeries(source).map(p => p.upload_bytes), ['0', '42', '0'])
  assert.equal(source.points.length, 1)
  assert.deepEqual(chartSeries({ ...source, collection_started_at: 0 }), [])
  assert.deepEqual(trafficPaths([]), ['', ''])
  assert.doesNotMatch(trafficPaths(chartSeries(source)).join(), /NaN|Infinity/)
})
test('全年天汇总图表不展开为分钟，拒绝超大绘图范围', () => {
  const source = { collection_started_at: 28800, effective_from: 28800, to: 366 * 86400 - 28800, grain_seconds: 86400, points: [] }
  assert.equal(chartSeries(source).length, 366)
  assert.throws(() => chartSeries({ ...source, grain_seconds: 60 }), /范围/)
})
