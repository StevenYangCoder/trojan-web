<template>
  <div class="app-container traffic-page">
    <header><div><h1>流量详情 · {{ username }}</h1><p>北京时间（UTC+8） · 上传、下载以客户端视角统计</p></div><div class="actions"><el-button @click="router.push('/user')">返回用户管理</el-button><RetentionSettings v-if="isAdmin" @saved="load" /><el-button :loading="loading" @click="load">刷新</el-button></div></header>
    <el-radio-group v-model="range" :disabled="loading" @change="load"><el-radio-button v-for="item in ranges" :key="item[0]" :label="item[0]">{{ item[1] }}</el-radio-button></el-radio-group>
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
            <line x1="0" y1="200" x2="1000" y2="200" stroke="#dcdfe6" />
            <polyline :points="paths[0]" fill="none" stroke="#409eff" stroke-width="2" vector-effect="non-scaling-stroke" />
            <polyline :points="paths[1]" fill="none" stroke="#67c23a" stroke-width="2" vector-effect="non-scaling-stroke" />
            <line v-if="selected >= 0" :x1="selected * 1000 / Math.max(1, points.length - 1)" y1="0" :x2="selected * 1000 / Math.max(1, points.length - 1)" y2="200" stroke="#909399" stroke-dasharray="4" />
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
import { ref, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useStore } from 'vuex'
import RetentionSettings from './RetentionSettings.vue'
import { trafficSeries, trafficMinutes } from '@/api/traffic'
import { formatTrafficBytes, trafficTime, chartSeries, trafficPaths } from '@/utils/traffic.mjs'
const route = useRoute(), router = useRouter(), store = useStore()
const isAdmin = computed(() => store.state.isAdmin), username = computed(() => String(route.query.username || ''))
const ranges = [['today', '今天'], ['7d', '近七天'], ['15d', '近15天'], ['30d', '近30天'], ['3m', '近3个月'], ['6m', '近半年'], ['1y', '近一年']]
const range = ref('today'), loading = ref(false), error = ref(''), data = ref(null), minutes = ref([]), pageLoading = ref(false)
const cursor = ref(0), nextCursor = ref(0), cursors = ref([]), selected = ref(-1)
let generation = 0
const points = computed(() => data.value ? chartSeries(data.value) : []), paths = computed(() => trafficPaths(points.value))
const selectedPoint = computed(() => points.value[selected.value]), grainLabel = computed(() => ({ 60: '分钟', 3600: '小时', 86400: '天' })[data.value?.grain_seconds])
async function load() {
  const current = ++generation; loading.value = true; error.value = ''; data.value = null; minutes.value = []; selected.value = -1
  cursor.value = 0; nextCursor.value = 0; cursors.value = []
  try {
    const [summary, page] = await Promise.all([trafficSeries(username.value, range.value), trafficMinutes(username.value, range.value)])
    if (current !== generation) return
    data.value = summary; minutes.value = page.points; nextCursor.value = page.next_cursor
  } catch (e) { if (current === generation) error.value = e?.data?.message || '读取统计失败，请重试' } finally { if (current === generation) loading.value = false }
}
async function page(to, history) {
  const current = generation; pageLoading.value = true
  try { const result = await trafficMinutes(username.value, range.value, to); if (current !== generation) return; minutes.value = result.points; nextCursor.value = result.next_cursor; cursor.value = to; cursors.value = history } catch { /* 请求层显示错误。 */ } finally { pageLoading.value = false }
}
function next() { page(nextCursor.value, [...cursors.value, cursor.value]) }
function previous() { const history = [...cursors.value], to = history.pop(); page(to, history) }
function select(delta) { selected.value = Math.max(0, Math.min(points.value.length - 1, selected.value + delta)) }
function hover(event) { const rect = event.currentTarget.getBoundingClientRect(); selected.value = Math.max(0, Math.min(points.value.length - 1, Math.round((event.clientX - rect.left) / rect.width * (points.value.length - 1)))) }
watch(username, load, { immediate: true })
</script>
<style scoped>
.traffic-page { max-width: 1280px; } header, .actions, .panel-head, .axis, .pagination, .legend { display:flex; align-items:center; justify-content:space-between; gap:12px; }
header { margin-bottom:24px; } h1 { font-size:24px; margin:0 0 8px; } p, small, .panel-head span { color:#606266; font-size:13px; } h1 + p { margin:0; }
.el-radio-group { margin-bottom:20px; flex-wrap:wrap; } .el-alert, .el-card { margin-bottom:20px; } .totals { display:grid; grid-template-columns:repeat(3,1fr); gap:16px; } .totals span, .totals strong { display:block; } .totals strong { margin-top:12px; font-size:24px; } .totals .el-card { margin-bottom:20px; }
.chart svg { width:100%; display:block; min-height:160px; } .chart:focus-visible { outline:2px solid #409eff; outline-offset:4px; } .legend { justify-content:flex-start; } .upload { color:#409eff; } .download { color:#529b2e; } .tooltip { min-height:20px; } .pagination { justify-content:flex-end; margin-top:16px; } .note { line-height:1.8; }
@media(max-width:700px) { header { align-items:flex-start; flex-direction:column; } .actions { flex-wrap:wrap; } .totals { grid-template-columns:1fr; gap:0; } .totals strong { font-size:20px; } .panel-head { align-items:flex-start; flex-direction:column; } }
</style>
