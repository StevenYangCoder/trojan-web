<template>
  <el-dialog :model-value="modelValue" :title="index < 0 ? '添加出站节点' : '编辑出站节点'" width="min(560px, 94vw)" :show-close="!saving" :close-on-click-modal="!saving" :close-on-press-escape="!saving" @update:model-value="$emit('update:modelValue', $event)" @closed="closeEditor">
    <el-form :disabled="saving" label-position="top" @submit.prevent="save">
      <el-form-item label="节点名称"><el-input v-model="form.name" maxlength="80" placeholder="例如 jp" autofocus /></el-form-item>
      <div class="proxy-fields">
        <el-form-item label="服务器地址"><el-input v-model="form.server" placeholder="IP 或域名，不含协议与端口" /></el-form-item>
        <el-form-item label="端口"><el-input-number v-model="form.port" :min="1" :max="65535" /></el-form-item>
      </div>
      <div class="proxy-fields">
        <el-form-item label="上游用户名（可选）"><el-input v-model="form.username" autocomplete="off" /></el-form-item>
        <el-form-item label="上游密码（可选）"><el-input v-model="form.password" type="password" show-password autocomplete="new-password" /></el-form-item>
      </div>
      <el-checkbox v-model="form.udp">节点支持 UDP ASSOCIATE（仅 SOCKS5）</el-checkbox>
      <p class="hint">自动识别 SOCKS5、HTTPS、HTTP；多协议可用时优先 SOCKS5。上游凭据仅用于连接此落地节点。</p>
      <p class="hint">测试从当前服务器经代理访问固定 HTTPS 地址，不保存节点，不验证 UDP。</p>
      <el-alert v-if="probeResult" :title="probeResult.message" :description="`${probeResult.protocol ? probeResult.protocol.toUpperCase() + ' · ' : ''}${probeResult.target} · ${probeResult.elapsed_ms} ms`" :type="probeResult.ok ? 'success' : 'error'" :closable="false" show-icon role="status" />
      <el-alert v-if="error" :title="error" type="error" :closable="false" />
    </el-form>
    <template #footer><el-button :loading="testing" :disabled="saving" @click="testProxy">测试代理</el-button><el-button :disabled="saving" @click="$emit('update:modelValue', false)">取消</el-button><el-button type="primary" :loading="saving" :disabled="testing" @click="save">保存并生效</el-button></template>
  </el-dialog>
</template>

<script setup>
import { reactive, ref, watch, onBeforeUnmount } from 'vue'
import { testRoutingProxy } from '@/api/routing'
const props = defineProps({ modelValue: Boolean, proxy: Object, index: Number, proxies: Array, username: String, saveNode: Function })
const emit = defineEmits(['update:modelValue'])
const form = reactive({})
const error = ref('')
const testing = ref(false), saving = ref(false), probeResult = ref(null)
let controller = null, generation = 0
function cancelTest() { generation++; controller?.abort(); controller = null; testing.value = false; probeResult.value = null }
function closeEditor() { cancelTest(); form.password = '' }
watch(form, () => { cancelTest(); error.value = '' })
onBeforeUnmount(cancelTest)
watch(() => props.modelValue, visible => {
  cancelTest()
  if (!visible) return
  Object.assign(form, { name: '', type: 'auto', server: '', port: 1080, username: '', password: '', udp: false }, props.proxy || {}, { type: 'auto' })
  error.value = ''
})
function connectionValue() {
  const value = { ...form, name: (form.name || '').trim(), server: (form.server || '').trim() }
  if (!value.server || /[/\s]/.test(value.server) || !Number.isInteger(value.port) || value.port < 1 || value.port > 65535) { error.value = '请填写有效的服务器地址和端口。'; return null }
  if ((!value.username && value.password) || new TextEncoder().encode(value.username).length > 255 || new TextEncoder().encode(value.password).length > 255) { error.value = '上游用户名和密码无效或超过 255 字节。'; return null }
  return value
}
async function testProxy() {
  if (testing.value) return
  error.value = ''; probeResult.value = null
  const value = connectionValue()
  if (!value) return
  const id = ++generation
  controller = new AbortController(); testing.value = true
  try {
    const result = await testRoutingProxy(props.username, value, controller.signal)
    if (id === generation && props.modelValue) probeResult.value = result
  } catch (failure) {
    if (id === generation && props.modelValue) error.value = failure?.data?.message || '代理测试请求失败，请稍后重试。'
  } finally { if (id === generation) { testing.value = false; controller = null } }
}
async function save() {
  if (saving.value || testing.value) return
  const value = connectionValue()
  if (!value) return
  if (!value.name || /[,\r\n]/.test(value.name) || ['DIRECT', 'REJECT'].includes(value.name)) { error.value = '节点名称不能为空、包含逗号或使用保留名称。'; return }
  if (props.proxies.some((other, index) => index !== props.index && other.name === value.name)) { error.value = '节点名称已经存在。'; return }
  saving.value = true
  try { await props.saveNode(value, props.index); emit('update:modelValue', false) }
  catch (failure) { error.value = failure?.data?.message || failure?.message || '保存并生效失败，请重试。' }
  finally { saving.value = false }
}
</script>

<style scoped>
.proxy-fields { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 16px; }
.hint { font-size: 12px; color: var(--muted); line-height: 1.6; }
@media (max-width: 480px) { .proxy-fields { grid-template-columns: minmax(0, 1fr); gap: 0; } }
</style>
