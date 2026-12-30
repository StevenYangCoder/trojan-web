<template>
  <div>
    <div class="rule-builder">
      <el-form-item label="匹配类型"><el-select v-model="type" aria-label="匹配类型"><el-option v-for="(label, key) in types" :key="key" :label="label" :value="key" /></el-select></el-form-item>
      <el-form-item label="匹配内容"><el-input v-model="value" :placeholder="hint" aria-label="匹配内容" maxlength="512" /></el-form-item>
      <el-form-item label="使用出口"><el-select v-model="target" aria-label="使用出口"><el-option v-for="name in targets" :key="name" :label="name" :value="name" /></el-select></el-form-item>
      <el-button @click="add">添加规则</el-button>
    </div>
    <el-checkbox v-if="type.startsWith('IP-CIDR')" v-model="noResolve" :disabled="disabled">不触发 DNS 解析（no-resolve）</el-checkbox>
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <ol class="rules-list">
      <li v-for="(raw, index) in visibleRules" :key="index" class="rule-row">
        <div class="rule-content"><span>{{ index + 1 }}.</span><code>{{ raw }}</code></div>
        <div class="rule-actions">
          <el-button size="small" :disabled="disabled || index === 0" :aria-label="`上移第 ${index + 1} 条规则`" @click="move(index, -1)">↑</el-button>
          <el-button size="small" :disabled="disabled || index === visibleRules.length - 1" :aria-label="`下移第 ${index + 1} 条规则`" @click="move(index, 1)">↓</el-button>
          <el-button size="small" :disabled="disabled" :aria-label="`删除第 ${index + 1} 条规则`" @click="remove(index)">删除</el-button>
        </div>
      </li>
    </ol>
    <el-empty v-if="!visibleRules.length" description="尚无匹配规则，所有请求使用默认出口" :image-size="48" />
    <div class="default-rule"><label>默认出口（最后一条 MATCH）</label><el-select :model-value="defaultTarget" aria-label="默认出口" :disabled="disabled" @update:model-value="updateDefault"><el-option v-for="name in targets" :key="name" :label="name" :value="name" /></el-select></div>
    <details class="raw-editor"><summary>直接编辑 Clash 规则</summary><el-input v-model="rawText" type="textarea" :rows="8" :disabled="disabled" aria-label="Clash 规则文本" @focus="editing = true" @blur="finishText" /><p class="hint">每行一条规则，不含 rules: 或列表前缀。最后一条必须是 MATCH。完成输入并移出文本框后自动保存生效。</p></details>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { parseRule, insertRule, moveRule, setDefaultOutbound, rulesFromText } from '@/utils/routing-model.mjs'
const props = defineProps({ rules: Array, proxies: Array, disabled: Boolean })
const emit = defineEmits(['update'])
const types = { 'DOMAIN-SUFFIX': '域名后缀', DOMAIN: '完整域名', 'DOMAIN-KEYWORD': '域名关键词', 'IP-CIDR': 'IPv4 网段', 'IP-CIDR6': 'IPv6 网段', 'DST-PORT': '目标端口', NETWORK: '网络类型' }
const type = ref('DOMAIN-SUFFIX'), value = ref(''), target = ref('DIRECT'), noResolve = ref(true), error = ref(''), rawText = ref(''), editing = ref(false)
const targets = computed(() => ['DIRECT', 'REJECT', ...props.proxies.map(proxy => proxy.name)])
const visibleRules = computed(() => parseRule(props.rules.at(-1) || '').type === 'MATCH' ? props.rules.slice(0, -1) : props.rules)
const defaultTarget = computed(() => parseRule(props.rules.at(-1) || '').type === 'MATCH' ? parseRule(props.rules.at(-1)).target : '')
const hint = computed(() => ({ NETWORK: 'tcp 或 udp', 'DST-PORT': '80/443/8000-8080', 'IP-CIDR': '192.0.2.0/24', 'IP-CIDR6': '2001:db8::/32' }[type.value] || '例如 example.com'))
watch(() => props.rules, rules => { if (!editing.value) rawText.value = rules.join('\n') }, { immediate: true, deep: true })
watch(targets, names => { if (!names.includes(target.value)) target.value = 'DIRECT' })
function add() {
  error.value = ''
  if (!value.value.trim() || /[,\r\n]/.test(value.value)) { error.value = '请填写不含逗号或换行的匹配内容。'; return }
  if (props.rules.length >= 512) { error.value = '每个用户最多配置 512 条规则。'; return }
  const option = type.value.startsWith('IP-CIDR') && noResolve.value ? ',no-resolve' : ''
  emit('update', insertRule(props.rules, `${type.value},${value.value.trim()},${target.value}${option}`)); value.value = ''
}
function move(index, offset) { emit('update', moveRule(props.rules, index, offset)) }
function remove(index) { emit('update', props.rules.filter((_, i) => i !== index)) }
function updateDefault(name) { emit('update', setDefaultOutbound(props.rules, name)) }
function finishText() {
  editing.value = false
  const rules = rulesFromText(rawText.value)
  if (rules.join('\n') !== props.rules.join('\n')) emit('update', rules)
}
</script>

<style scoped>
.rule-builder { display: grid; grid-template-columns: 144px minmax(120px, 1fr) 160px auto; gap: 12px; align-items: center; }
.rules-list { list-style: none; padding: 0; }
.rule-row { display: flex; gap: 16px; align-items: center; justify-content: space-between; border-bottom: 1px solid var(--line); padding: 12px 0; }
.rule-content { display: flex; gap: 12px; min-width: 0; overflow-wrap: anywhere; }
.rule-content code { white-space: pre-wrap; }
.rule-actions { display: flex; flex-shrink: 0; }
.default-rule { display: flex; justify-content: space-between; align-items: center; gap: 16px; padding: 16px 0; }
.default-rule .el-select { width: 200px; }
.raw-editor { margin-top: 16px; } summary { cursor: pointer; margin-bottom: 16px; color: var(--up); }
.hint { font-size: 12px; color: var(--muted); }
@media (max-width: 1000px) { .rule-builder { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 600px) { .rule-builder { grid-template-columns: minmax(0, 1fr); } .rule-row, .default-rule { align-items: flex-start; flex-direction: column; } .rule-actions { align-self: flex-end; } }
</style>
