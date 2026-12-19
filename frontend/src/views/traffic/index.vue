<template>
  <div class="app-container traffic-page">
    <header><div><h1>流量详情 · {{ username }}</h1><p>北京时间（UTC+8） · 上传、下载以客户端视角统计</p></div><div class="actions"><el-button @click="router.push('/user')">返回用户管理</el-button><div class="polling-control"><span>自动更新</span><el-select v-model="pollSeconds" aria-label="详情自动更新频率" @change="changePolling"><el-option v-for="seconds in trafficPollingOptions" :key="seconds" :label="`每 ${seconds} 秒`" :value="seconds" /></el-select></div></div></header>
    <el-radio-group v-model="range" :disabled="loading" @change="load()"><el-radio-button v-for="item in ranges" :key="item[0]" :label="item[0]">{{ item[1] }}</el-radio-button></el-radio-group>
    <el-alert v-if="error" :title="error" type="error" :closable="false" />
    <div v-if="data" v-loading="loading">
      <el-alert v-if="!data.collection_started_at" title="尚未启用分钟采集，请升级并重启内核。升级前的累计流量无法还原成历史明细。" type="warning" :closable="false" />
      <el-alert v-else-if="data.partial_history" :title="`该时段历史不完整，仅显示 ${trafficTime(data.effective_from)} 起已采集且仍保留的数据。`" type="info" :closable="false" />
      <div class="totals"><el-card shadow="never"><span>上传</span><strong>{{ formatTrafficBytes(data.upload_bytes) }}</strong></el-card><el-card shadow="never"><span>下载</span><strong>{{ formatTrafficBytes(data.download_bytes) }}</strong></el-card><el-card shadow="never"><span>合计</span><strong>{{ formatTrafficBytes(BigInt(data.upload_bytes) + BigInt(data.download_bytes)) }}</strong></el-card></div>
      <el-card shadow="never">
        <template #header><div class="panel-head"><b>流量趋势</b><span>{{ grainLabel }}汇总 · 保存 {{ data.retention_days }} 天</span></div></template>
        <div v-if="points.length" class="chart" tabindex="0" role="group" aria-label="流量趋势图，使用左右方向键查看各时间点" @keydown.left.prevent="select(-1)" @keydown.right.prevent="select(1)">
          <p class="legend"><span class="upload">● 上传</span><span class="download">● 下载</span><span>每{{ grainLabel }}字节量</span></p>
          <svg viewBox="0 0 1000 210" role="img" aria-label="上传和下载流量趋势" @mousemove="hover" @mouseleave="selected = -1">
            <line v-for="y in [40,80,120,160]" :key="y" x1="0" :y1="y" x2="1000" :y2="y" stroke="var(--line)" stroke-dasharray="5 5" />
            <line x1="0" y1="200" x2="1000" y2="200" stroke="var(--line)" />
            <polyline :points="paths[0]" fill="none" stroke="var(--up)" stroke-width="2" vector-effect="non-scaling-stroke" />
            <polyline :points="paths[1]" fill="none" stroke="var(--down)" stroke-width="2" vector-effect="non-scaling-stroke" />
            <line v-if="selected >= 0" :x1="selected * 1000 / Math.max(1, points.length - 1)" y1="0" :x2="selected * 1000 / Math.max(1, points.length - 1)" y2="200" stroke="var(--muted)" stroke-dasharray="4" />
          </svg>
          <div class="axis"><small>{{ trafficTime(points[0].start) }}</small><small>{{ trafficTime(points[points.length - 1].start) }}</small></div>
          <p class="tooltip" aria-live="polite">{{ selectedPoint ? `${trafficTime(selectedPoint.start)} · 上传 ${formatTrafficBytes(selectedPoint.upload_bytes)} · 下载 ${formatTrafficBytes(selectedPoint.download_bytes)}` : '移动鼠标或使用左右方向键查看时间点' }}</p>
        </div>
        <el-empty v-else description="该范围暂无已采集数据" :image-size="64" />
      </el-card>
      <el-card shadow="never">
        <template #header><div class="panel-head"><b>1 分钟明细</b><span>仅显示有流量的分钟 · 时间倒序</span></div></template>
        <el-table :data="minutes" v-loading="pageLoading" empty-text="该范围没有非零分钟记录">
          <el-table-column label="分钟（北京时间）" min-width="180"><template #default="{ row }">{{ trafficTime(row.start) }}</template></el-table-column>
          <el-table-column label="上传" min-width="100"><template #default="{ row }">{{ formatTrafficBytes(row.upload_bytes) }}</template></el-table-column>
          <el-table-column label="下载" min-width="100"><template #default="{ row }">{{ formatTrafficBytes(row.download_bytes) }}</template></el-table-column>
          <el-table-column label="合计" min-width="100"><template #default="{ row }">{{ formatTrafficBytes(BigInt(row.upload_bytes) + BigInt(row.download_bytes)) }}</template></el-table-column>
        </el-table>
        <div class="pagination"><el-button :disabled="!cursors.length || pageLoading || loading" @click="previous">上一页</el-button><span>第 {{ cursors.length + 1 }} 页</span><el-button :disabled="!nextCursor || pageLoading || loading" @click="next">下一页</el-button></div>
      </el-card>
      <p class="note">更新于 {{ trafficTime(data.as_of) }}。当前分钟显示已上报流量，通常延迟不超过 1 分钟；归档汇总保留分钟明细。历史清理不影响账号累计用量或配额。</p>
    </div>
  </div>
</template>
<script setup>
import { ref, computed, watch, onScopeDispose } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave } from 'vue-router'
import { trafficSeries, trafficMinutes } from '@/api/traffic'
import { formatTrafficBytes, trafficTime, chartSeries, trafficPaths } from '@/utils/traffic.mjs'
import { trafficPollingOptions, trafficPollingSeconds, createTrafficPoller } from '@/utils/traffic-polling.mjs'
const route = useRoute(), router = useRouter()
const username = computed(() => String(route.query.username || ''))
const ranges = [['today', '今天'], ['7d', '近七天'], ['15d', '近15天'], ['30d', '近30天'], ['3m', '近3个月'], ['6m', '近半年'], ['1y', '近一年']]
const range = ref('today'), loading = ref(false), error = ref(''), data = ref(null), minutes = ref([]), pageLoading = ref(false)
const cursor = ref(0), nextCursor = ref(0), cursors = ref([]), selected = ref(-1)
let generation = 0, requestController = null, requestPending = false
const pollSeconds = ref(savedPolling())
const poller = createTrafficPoller(() => load(true))
// savedPolling 仅保存本浏览器的显示偏好，不改变服务器采集粒度。
function savedPolling() {
  try { return trafficPollingSeconds(localStorage.getItem('trafficPollingSeconds')) } catch { return 15 }
}
function changePolling(value) {
  pollSeconds.value = trafficPollingSeconds(value)
  try { localStorage.setItem('trafficPollingSeconds', String(pollSeconds.value)) } catch { /* 浏览器禁止存储时仍可使用当前选择。 */ }
  if (route.name === 'traffic' && username.value.trim()) poller.start(pollSeconds.value)
}
const points = computed(() => data.value ? chartSeries(data.value) : []), paths = computed(() => trafficPaths(points.value))
const selectedPoint = computed(() => points.value[selected.value]), grainLabel = computed(() => ({ 60: '分钟', 3600: '小时', 86400: '天' })[data.value?.grain_seconds])
// cancelRequests 防止离场动画期间的迟到响应影响用户列表。
function cancelRequests() {
  generation++
  requestController?.abort()
  requestController = null
  requestPending = false
}
async function load(background = false) {
  // 返回列表会清空 query；此时旧组件尚未卸载，不能再查询空账号。
  if (route.name !== 'traffic' || !username.value.trim()) return
  if (background && (requestPending || loading.value || pageLoading.value)) return
  cancelRequests()
  requestController = new AbortController()
  const signal = requestController.signal
  const current = generation
  requestPending = true
  if (!background) {
    loading.value = true; error.value = ''; data.value = null; minutes.value = []; selected.value = -1
    cursor.value = 0; nextCursor.value = 0; cursors.value = []; pageLoading.value = false
  }
  // 后台更新保留当前明细页和已有图表，避免每次轮询跳回第一页或闪烁。
  const currentCursor = background ? cursor.value : 0
  try {
    const [summary, page] = await Promise.all([trafficSeries(username.value, range.value, signal), trafficMinutes(username.value, range.value, currentCursor, signal)])
    if (current !== generation) return
    data.value = summary; minutes.value = page.points; nextCursor.value = page.next_cursor; error.value = ''
  } catch (e) { if (!signal.aborted && current === generation) error.value = e?.data?.message || '读取统计失败，请重试' } finally { if (current === generation) { loading.value = false; requestPending = false } }
}
async function page(to, history) {
  if (route.name !== 'traffic' || !username.value.trim() || loading.value || pageLoading.value) return
  cancelRequests()
  requestController = new AbortController()
  requestPending = true
  const signal = requestController.signal
  const current = generation; pageLoading.value = true
  try { const result = await trafficMinutes(username.value, range.value, to, signal); if (current !== generation) return; minutes.value = result.points; nextCursor.value = result.next_cursor; cursor.value = to; cursors.value = history } catch { /* 请求层显示错误。 */ } finally { if (current === generation) { pageLoading.value = false; requestPending = false } }
}
function next() { page(nextCursor.value, [...cursors.value, cursor.value]) }
function previous() { const history = [...cursors.value], to = history.pop(); page(to, history) }
function select(delta) { selected.value = Math.max(0, Math.min(points.value.length - 1, selected.value + delta)) }
function hover(event) { const rect = event.currentTarget.getBoundingClientRect(); selected.value = Math.max(0, Math.min(points.value.length - 1, Math.round((event.clientX - rect.left) / rect.width * (points.value.length - 1)))) }
function stopDetails() { poller.stop(); cancelRequests() }
onBeforeRouteLeave(stopDetails)
onScopeDispose(stopDetails)
watch(username, () => {
  poller.stop()
  if (route.name !== 'traffic' || !username.value.trim()) return
  load()
  poller.start(pollSeconds.value)
}, { immediate: true })
</script>
<style scoped>

.polling-control { display:flex; align-items:center; gap:8px; font-size:13px; color:var(--el-text-color-regular); }
.polling-control .el-select { width:120px; } header, .actions, .panel-head, .axis, .pagination, .legend { display:flex; align-items:center; justify-content:space-between; gap:12px; }
header { margin-bottom:24px; } h1 { font-size:24px; margin:0 0 8px; } p, small, .panel-head span { color:var(--muted); font-size:13px; } h1 + p { margin:0; }
.el-radio-group { margin-bottom:20px; flex-wrap:wrap; } .el-alert, .el-card { margin-bottom:20px; } .totals { display:grid; grid-template-columns:repeat(3,1fr); gap:16px; } .totals span, .totals strong { display:block; } .totals strong { margin-top:12px; font-size:24px; } .totals .el-card { margin-bottom:20px; }
.chart svg { width:100%; display:block; min-height:160px; } .chart:focus-visible { outline:2px solid var(--up); outline-offset:4px; } .legend { justify-content:flex-start; } .upload { color:var(--up); } .download { color:var(--down); } .tooltip { min-height:20px; } .pagination { justify-content:flex-end; margin-top:16px; } .note { line-height:1.8; }
@media(max-width:700px) { header { align-items:flex-start; flex-direction:column; } .actions { flex-wrap:wrap; } .totals { grid-template-columns:1fr; gap:0; } .totals strong { font-size:20px; } .panel-head { align-items:flex-start; flex-direction:column; } }
</style>
