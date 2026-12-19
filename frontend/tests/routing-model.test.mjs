import test from 'node:test';
import assert from 'node:assert/strict';
import { parseRule, renameOutbound, outboundReferences, insertRule, moveRule, setDefaultOutbound, rulesFromText } from '../src/utils/routing-model.mjs';

test('重命名只更新出口，保留同名域名和 no-resolve', () => {
  const rules = ['DOMAIN,jp,jp', 'IP-CIDR,192.0.2.0/24,jp,no-resolve', 'MATCH,jp'];
  assert.deepEqual(renameOutbound(rules, 'jp', 'tokyo'), ['DOMAIN,jp,tokyo', 'IP-CIDR,192.0.2.0/24,tokyo,no-resolve', 'MATCH,tokyo']);
  assert.deepEqual(outboundReferences(rules, 'jp'), [1, 2, 3]);
  assert.equal(rules[0], 'DOMAIN,jp,jp');
});

test('新增与排序规则不会越过默认 MATCH', () => {
  const rules = ['DOMAIN,a.example,jp', 'DOMAIN,b.example,us', 'MATCH,DIRECT'];
  assert.deepEqual(insertRule(rules, 'DST-PORT,25,REJECT'), ['DOMAIN,a.example,jp', 'DOMAIN,b.example,us', 'DST-PORT,25,REJECT', 'MATCH,DIRECT']);
  assert.deepEqual(moveRule(rules, 0, 1), ['DOMAIN,b.example,us', 'DOMAIN,a.example,jp', 'MATCH,DIRECT']);
  assert.equal(moveRule(rules, 1, 1), rules);
  assert.equal(moveRule(rules, 2, -1), rules);
  assert.deepEqual(setDefaultOutbound(rules, 'us'), ['DOMAIN,a.example,jp', 'DOMAIN,b.example,us', 'MATCH,us']);
});

test('Clash 文本保留优先级并能补充缺失的默认规则', () => {
  assert.deepEqual(rulesFromText(' DOMAIN,a.example,jp\r\n\nMATCH,DIRECT\n'), ['DOMAIN,a.example,jp', 'MATCH,DIRECT']);
  assert.deepEqual(setDefaultOutbound([], 'DIRECT'), ['MATCH,DIRECT']);
  assert.equal(parseRule('DOMAIN,example.com,REJECT').target, 'REJECT');
});
