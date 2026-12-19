// parseRule 只拆分当前内核支持的平面规则，不执行网络请求。
export function parseRule(raw) {
  const parts = raw.split(',').map(part => part.trim());
  return { type: parts[0], value: parts[0] === 'MATCH' ? '' : parts[1] ?? '', target: parts[parts[0] === 'MATCH' ? 1 : 2] ?? '', parts };
}

// renameOutbound 在重命名节点时只更新出口字段，保留域名等匹配内容。
export function renameOutbound(rules, previous, next) {
  return rules.map(raw => {
    const rule = parseRule(raw);
    if (rule.target !== previous) return raw;
    rule.parts[rule.type === 'MATCH' ? 1 : 2] = next;
    return rule.parts.join(',');
  });
}

// outboundReferences 返回仍在引用节点的规则行号，供删除前提示。
export function outboundReferences(rules, name) {
  return rules.flatMap((raw, index) => parseRule(raw).target === name ? [index + 1] : []);
}

// insertRule 把新规则放在最终 MATCH 前面，保证默认规则仍在末尾。
export function insertRule(rules, raw) {
  const next = [...rules];
  const index = next.length && parseRule(next.at(-1)).type === 'MATCH' ? next.length - 1 : next.length;
  next.splice(index, 0, raw);
  return next;
}

// moveRule 调整匹配优先级，禁止越过或移动默认 MATCH。
export function moveRule(rules, index, offset) {
  const target = index + offset;
  if (index < 0 || target < 0 || index >= rules.length || target >= rules.length || parseRule(rules[index]).type === 'MATCH' || parseRule(rules[target]).type === 'MATCH') return rules;
  const next = [...rules];
  [next[index], next[target]] = [next[target], next[index]];
  return next;
}

// setDefaultOutbound 修改最终 MATCH；文本模式缺少默认规则时追加一条。
export function setDefaultOutbound(rules, target) {
  const next = [...rules];
  if (next.length && parseRule(next.at(-1)).type === 'MATCH') next[next.length - 1] = `MATCH,${target}`;
  else next.push(`MATCH,${target}`);
  return next;
}

// rulesFromText 保留用户输入的规则顺序并忽略空行。
export function rulesFromText(text) {
  return text.split(/\r?\n/).map(line => line.trim()).filter(Boolean);
}
