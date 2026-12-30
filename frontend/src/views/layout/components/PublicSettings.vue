<template>
  <el-dialog v-model="visible" append-to-body :title="$t('navbar.publicSettings')" width="min(480px, 92vw)" :close-on-click-modal="!busy" :show-close="!busy" :close-on-press-escape="!busy">
    <h2>流量统计</h2>
    <el-form label-position="top" @submit.prevent="save">
      <el-form-item label="全局流量保存天数"><el-input-number v-model="days" :min="1" :max="36500" :precision="0" :disabled="busy" /></el-form-item>
      <p>对所有用户生效，默认 365 天。分钟明细、小时和天汇总使用相同保存期，过期数据自动清理。</p>
      <el-alert title="缩短保存期会永久删除超期历史；延长保存期无法恢复已删除的数据。" type="warning" :closable="false" />
    </el-form>
    <template #footer><el-button :disabled="busy" @click="visible = false">取消</el-button><el-button type="primary" :loading="busy" @click="save">保存设置</el-button></template>
  </el-dialog>
</template>
<script setup>
import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { trafficSettings, saveTrafficSettings } from '@/api/traffic'
const visible = ref(false), busy = ref(false), days = ref(365), original = ref({})
async function open() {
  try { original.value = await trafficSettings(); days.value = original.value.retention_days; visible.value = true } catch { /* 请求层显示错误。 */ }
}
async function save() {
  if (busy.value || !Number.isInteger(days.value)) return
  busy.value = true
  try {
    const shrink = days.value < original.value.retention_days
    if (shrink) await ElMessageBox.confirm(`超过 ${days.value} 天的历史会永久删除，确定缩短保存期？`, '确认删除超期历史', { type: 'warning', confirmButtonText: '确认缩短', cancelButtonText: '取消' })
    await saveTrafficSettings({ retention_days: days.value, version: original.value.version, confirm_shrink: shrink })
    ElMessage.success('保存期已更新，过期数据将自动清理'); visible.value = false
  } catch { /* 取消或请求层显示错误。 */ } finally { busy.value = false }
}
defineExpose({ open })
</script>
<style scoped>
h2 { margin: 0 0 20px; font-size: 16px; line-height: 1.5; }
p { color: var(--el-text-color-regular); line-height: 1.7; }
</style>
