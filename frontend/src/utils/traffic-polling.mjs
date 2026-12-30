export const trafficPollingOptions = Object.freeze([5, 10, 15, 30, 60])

// trafficPollingSeconds 兼容浏览器保存的字符串，非法值回到默认 15 秒。
export function trafficPollingSeconds(value) {
    const seconds = Number(value)
    return trafficPollingOptions.includes(seconds) ? seconds : 15
}

// createTrafficPoller 等待上一次请求结束再计时，切换频率或停止时让旧定时器失效。
export function createTrafficPoller(update) {
    let timer = null, active = false, running = false, revision = 0, delay = 15000
    function stop() {
        active = false
        revision++
        clearTimeout(timer)
        timer = null
    }
    function schedule(version) {
        if (!active || version !== revision) return
        timer = setTimeout(async () => {
            timer = null
            if (!active || version !== revision) return
            if (running) { schedule(version); return }
            running = true
            try { await update() } catch { /* 请求层显示错误，下一周期继续重试。 */ }
            finally {
                running = false
                schedule(version)
            }
        }, delay)
    }
    function start(seconds = 15) {
        stop()
        delay = trafficPollingSeconds(seconds) * 1000
        active = true
        schedule(revision)
    }
    return { start, stop }
}
