<template>
  <div class="overview">
    <header class="page-head">
      <h1>{{ $t('console.overview') }}</h1>
      <span class="cadence" :class="{ stale }">{{ stale ? $t('console.stale') : $t('console.cadence') }}</span>
    </header>
    <UsageStrip :upload="uploadData" :download="downloadData" :total="totalData">
      <div>
        <span><el-icon><User /></el-icon>{{ $t('console.users') }}</span>
        <button class="user-link" @click="navigate('/user')" :aria-label="$t('route.user')">
          {{ userList.length }} <el-icon><ArrowRight /></el-icon>
        </button>
      </div>
    </UsageStrip>
    <div v-if="isAdmin" class="monitors">
      <section class="surface network">
        <h2>{{ $t('console.network') }}</h2>
        <div class="rates">
          <span class="up">↑ {{ $t('dashboard.upload') }} <b>{{ netSpeed.up || '—' }}</b></span>
          <span class="down">↓ {{ $t('dashboard.download') }} <b>{{ netSpeed.down || '—' }}</b></span>
        </div>
        <div class="plot" tabindex="0" :aria-label="$t('console.network')" role="group"
             @pointermove="inspect" @pointerleave="cursor = null" @blur="cursor = null"
             @keydown.left.prevent="step(-1)" @keydown.right.prevent="step(1)" @keydown.esc="cursor = null">
          <div v-for="n in [1, .75, .5, .25, 0]" :key="n">{{ speed(n * peak) }}</div>
          <svg viewBox="0 0 600 180" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <linearGradient v-for="key in ['up','down']" :id="'area-'+key" :key="key" :class="key" x2="0" y2="1">
                <stop stop-color="currentColor" stop-opacity=".17"/>
                <stop offset="1" stop-color="currentColor" stop-opacity=".01"/>
              </linearGradient>
            </defs>
            <g v-if="samples.length > 1">
              <polygon v-for="key in ['up','down']" :key="key" :points="'0,180 '+line(key)+' 600,180'" :fill="'url(#area-'+key+')'" />
            </g>
            <polyline stroke-linejoin="round" v-for="key in ['up','down']" :key="key" :class="key" :points="line(key)"
              vector-effect="non-scaling-stroke" stroke="currentColor" stroke-width="2" fill="none" />
          </svg>
          <aside v-if="point" :style="{ left: position + '%' }">
            <div class="readout" :class="{ flip: position > 50 }" aria-live="polite">
              <time>{{ point.time }}</time>
              <span class="up">↑ {{ speed(point.up) }}</span>
              <span class="down">↓ {{ speed(point.down) }}</span>
            </div>
          </aside>
          <small v-if="samples.length < 2">{{ $t('console.collecting') }}</small>
        </div>
        <div v-if="samples.length > 1" class="timestamps"><span>{{ samples[0]?.time }}</span><span>{{ samples.at(-1)?.time }}</span></div>
      </section>
      <section class="surface resources">
        <h2>{{ $t('console.resources') }}</h2>
        <div v-for="[name, item] in [['CPU',cpu],[$t('dashboard.memory'),memory],['Swap',swap],[$t('dashboard.disk'),disk]]" :key="name">
          <div class="resource-label">
            <b>{{ name }}</b>
            <small v-if="item.total">{{ item.used }} / {{ item.total }}</small>
            <strong>{{ samples.length ? item.percentage + '%' : '—' }}</strong>
          </div>
          <el-progress :percentage="Math.min(100, item.percentage)" :color="item.color" :show-text="false" :stroke-width="5" />
        </div>
      </section>
    </div>
    <section class="surface runtime">
      <h2>{{ $t('console.runtime') }}</h2>
      <dl>
        <div><dt>{{ $t('console.version') }}</dt><dd>{{ trojanVersion || '—' }}</dd></div>
        <div><dt>{{ $t('console.uptime') }}</dt><dd>{{ trojanUptime || '—' }}</dd></div>
        <div v-if="isAdmin"><dt>{{ $t('console.connections') }} (TCP / UDP)</dt><dd>{{ netCount || '—' }}</dd></div>
        <div v-if="isAdmin"><dt>{{ $t('dashboard.load') }} (1 / 5 / 15 {{ $t('console.minutes') }})</dt><dd>{{ load || '—' }}</dd></div>
      </dl>
    </section>
  </div>
</template>

<script>
import UsageStrip from '@/components/UsageStrip.vue'
import { User, ArrowRight } from '@element-plus/icons-vue'
import { version, serverInfo } from '@/api/common'
import { userList } from '@/api/user'
import { readablizeBytes } from '@/utils/common'
import { mapState } from 'vuex'

export default {
    components: { UsageStrip, User, ArrowRight },
    data() {
        return {
            timer: null,
            trojanVersion: '',
            trojanUptime: '',
            cursor: null,
            samples: [],
            stale: false,
            userList: [],
            downloadData: 0,
            uploadData: 0,
            totalData: 0,
            cpu: { percentage: 0, color: '' },
            memory: { percentage: 0, used: 0, total: 0, color: '' },
            swap: { percentage: 0, used: 0, total: 0, color: '' },
            disk: { percentage: 0, used: 0, total: 0, color: '' },
            load: '',
            netSpeed: { up: '', down: '' },
            netCount: ''
        }
    },
    computed: {
        point() {
            return this.samples.length > 1 && this.cursor !== null ? this.samples[this.cursor] : null
        },
        position() {
            return 100 * this.cursor / Math.max(1, this.samples.length - 1)
        },
        peak() {
            return Math.max(4, ...this.samples.flatMap(point => [point.up, point.down]))
        },
        ...mapState(['isAdmin'])
    },
    created() {
        this.$store.commit('SET_NPROGRESS', false)
        this.getVersion()
        this.getUserList()
    },
    mounted() {
        if (this.isAdmin) {
            this.getServerInfo()
        }
        this.timer = setInterval(() => {
            if (this.isAdmin) {
                this.getServerInfo()
            }
            this.getVersion()
            this.getUserList()
        }, 6000)
    },
    unmounted() {
        this.$store.commit('SET_NPROGRESS', true)
        clearInterval(this.timer)
    },
    methods: {
        inspect(event) {
            const rect = event.currentTarget.getBoundingClientRect()
            const percent = Math.min(1, Math.max(0, (event.clientX - rect.left) / rect.width))
            this.cursor = Math.round(percent * Math.max(0, this.samples.length - 1))
        },
        step(by) {
            const last = this.samples.length - 1
            this.cursor = Math.max(0, Math.min(last, this.cursor === null ? last : this.cursor + by))
        },
        speed(bytes) {
            return bytes ? readablizeBytes(Math.max(1, Math.round(bytes))).replace('Bytes', 'B') + '/s' : '0 B/s'
        },
        line(key) {
            const last = this.samples.length - 1
            return this.samples.map((point, index) =>
                [600 * index / Math.max(1, last), 180 * (1 - point[key] / this.peak)].join(',')
            ).join(' ')
        },
        navigate(path) {
            this.$router.push({ path: path })
        },
        getServerInfo() {
            serverInfo().then((res) => {
                const data = res.Data
                this.cpu.percentage = parseFloat(data.cpu[0].toFixed(2))
                this.cpu.color = this.computeColor(this.cpu.percentage)
                this.memory = this.computePercent(data.memory)
                this.swap = this.computePercent(data.swap)
                this.disk = this.computePercent(data.disk)
                this.stale = false
                this.samples.push({ up: data.speed.Up, down: data.speed.Down, time: new Date().toLocaleTimeString() })
                if (this.samples.length > 51) this.samples.shift()
                this.netSpeed.up = this.speed(data.speed.Up)
                this.netSpeed.down = this.speed(data.speed.Down)
                this.netCount = data.netCount.tcp + ' / ' + data.netCount.udp
                this.load = [data.load.load1, data.load.load5, data.load.load15].map(value => value.toFixed(2)).join(' / ')
            }).catch(() => { this.stale = true })
        },
        computePercent(data) {
            const percent = parseFloat(data.usedPercent.toFixed(2))
            return {
                percentage: percent,
                used: readablizeBytes(data.used),
                total: readablizeBytes(data.total),
                color: this.computeColor(percent)
            }
        },
        computeColor(percent) {
            if (percent < 80) {
                return 'var(--up)'
            } else if (percent < 90) {
                return '#E6A23C'
            } else {
                return '#F56C6C'
            }
        },
        async getUserList() {
            const result = await userList()
            if (result.Msg === 'success') {
                const data = result.Data
                this.userList = data.userList || []
                let download = 0; let upload = 0
                for (let i = 0; i < this.userList.length; i++) {
                    download += this.userList[i].Download
                    upload += this.userList[i].Upload
                }
                this.downloadData = readablizeBytes(download)
                this.uploadData = readablizeBytes(upload)
                this.totalData = readablizeBytes(download + upload)
            } else {
                this.$message.error(result.Msg)
            }
        },
        async getVersion() {
            const result = await version()
            const data = result.Data
            this.trojanVersion = data.trojanVersion === 'Version' ? '' : data.trojanVersion
            this.trojanUptime = this.parseUptime(data.trojanUptime)
        },
        parseUptime(uptime) {
            let result = ''
            if (uptime.indexOf('-') !== -1) {
                const splitInfo = uptime.split('-')
                result += splitInfo[0] + `${this.$t('dashboard.day')} `
                const timeInfo = splitInfo[1].split(':')
                result += timeInfo[0] + `${this.$t('dashboard.hour')} `
                result += timeInfo[1] + `${this.$t('dashboard.minute')} `
                result += timeInfo[2] + `${this.$t('dashboard.second')} `
            } else {
                const splitInfo = uptime.split(':')
                if (splitInfo.length === 3) {
                    result += splitInfo[0] + `${this.$t('dashboard.hour')} `
                    result += splitInfo[1] + `${this.$t('dashboard.minute')} `
                    result += splitInfo[2] + `${this.$t('dashboard.second')} `
                } else if (splitInfo.length === 2) {
                    result += splitInfo[0] + `${this.$t('dashboard.minute')} `
                    result += splitInfo[1] + `${this.$t('dashboard.second')} `
                }
            }
            return result
        }
    }
}
</script>

<style scoped>
.cadence, small, dt, .timestamps { font-size:13px; color:var(--muted); }
.cadence::before { content:""; display:inline-block; width:8px; height:8px; margin-right:8px; background:var(--down); border-radius:50%; }
.stale::before { background:var(--el-color-danger); }
.user-link { padding:0; border:0; background:none; cursor:pointer; color:var(--ink); font:560 clamp(23px,2.4vw,32px)/1.25 system-ui; margin-top:9px; }
.monitors { display:grid; grid-template-columns:minmax(0, 1.95fr) minmax(330px, 1fr); gap:20px; margin-bottom:20px; }
section { padding:24px; }
.resources { display:grid; gap:28px; }
.resource-label, .rates, .timestamps { display:flex; align-items:center; gap:10px; margin-bottom:10px; flex-wrap:wrap; }
.resource-label strong { margin-left:auto; }
.rates { margin:18px 0 30px; column-gap:26px; }
.rates b { margin-left:5px; font-size:17px; }
.plot { position:relative; margin-left:90px; display:flex; flex-direction:column; justify-content:space-between; height:185px; }
.plot > div { line-height:0; font-size:11px; text-indent:-90px; color:var(--muted); border-top:1px dashed var(--line); }
.plot small { position:absolute; top:45%; left:35%; }
.plot { cursor:crosshair; }
.plot aside { position:absolute; inset-block:0; width:1px; background:var(--muted); pointer-events:none; }
.readout { position:absolute; top:12%; left:8px; display:grid; gap:4px; padding:10px 12px; border:1px solid var(--line); border-radius:8px; background:var(--el-bg-color-overlay); box-shadow:0 6px 22px #0002; font:12px/1.5 ui-monospace,monospace; white-space:nowrap; }
.readout.flip { left:auto; right:8px; }
.plot svg { width:100%; height:100%; position:absolute; overflow:visible; }
.timestamps { margin:10px 0 0 90px; justify-content:space-between; font-size:12px; }
dl { margin:18px 0 0; display:grid; grid-template-columns:repeat(4,minmax(0,1fr)); gap:18px; }
dd { font-size:16px; font-weight:550; margin:6px 0 0; overflow-wrap:anywhere; }
@media(max-width:900px) {
  .monitors { grid-template-columns:1fr; }
  dl { grid-template-columns:1fr 1fr; }
  section { padding:18px; }
}
</style>
