// formatTrafficBytes 保留整数精度，显示客户端视角的流量。
export function formatTrafficBytes(value) {
    let bytes = BigInt(value || '0'), unit = 1n, index = 0
    const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
    while (bytes >= unit * 1024n && index < units.length - 1) { unit *= 1024n; index++ }
    if (!index) return `${bytes} B`
    return `${bytes / unit}.${(bytes % unit * 100n / unit).toString().padStart(2, '0')} ${units[index]}`
}

// trafficTime 使用统一时区，避免浏览器所在地改变日期口径。
export function trafficTime(seconds) {
    return new Intl.DateTimeFormat('zh-CN', { timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(seconds * 1000))
}

// chartSeries 只为已采集且仍保留的区间补零；数据库仍然只保存非零分钟。
export function chartSeries(data) {
    if (!data.collection_started_at || data.effective_from >= data.to) return []
    const grain = data.grain_seconds, offset = grain === 86400 ? 28800 : 0
    const start = Math.floor((data.effective_from + offset) / grain) * grain - offset
    const count = Math.ceil((data.to - start) / grain)
    if (count > 1500 || count < 0) throw new Error('图表范围无效')
    const indexed = new Map(data.points.map(p => [p.start, p]))
    return Array.from({ length: count }, (_, i) => indexed.get(start + i * grain) || { start: start + i * grain, upload_bytes: '0', download_bytes: '0' })
}

// trafficPaths 使用整数比例生成折线，避免大字节数转换精度损失。
export function trafficPaths(points) {
    let max = 1n
    for (const p of points) for (const key of ['upload_bytes', 'download_bytes']) if (BigInt(p[key]) > max) max = BigInt(p[key])
    return ['upload_bytes', 'download_bytes'].map(key => points.map((p, i) => `${i * 1000 / Math.max(1, points.length - 1)},${200 - Number(BigInt(p[key]) * 19000n / max) / 100}`).join(' '))
}
