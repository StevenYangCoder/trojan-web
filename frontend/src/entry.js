import { mountLanguagePicker } from './utils/language-picker'
import { localizeHome } from './utils/home-locale.mjs'
import { loginParameters } from './utils/login-parameters.mjs'
import './entry.css'
import { mountHomeBody } from './utils/home-html.mjs'
import { setDark } from './appearance.js'
import sha224 from 'crypto-js/sha224'
const apiBase = (import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/$/, '')

const root = document.querySelector('#app')
let english = (localStorage.getItem('language') || navigator.language).startsWith('en')
document.documentElement.lang = english ? 'en' : 'zh-CN'
const t = (zh, en) => english ? en : zh
let loginTitle = t('登录', 'Sign in')
const failure = t('无法连接服务，请稍后重试', 'Unable to connect. Please try again.')
const endpoint = path => apiBase + '/auth/' + path

// 跨标签退出或从页面缓存恢复时重新检查登录状态。
addEventListener('storage', event => {
    if (event.key === 'token' || event.key === null) location.reload()
})
addEventListener('pageshow', event => { if (event.persisted) location.reload() })

async function openSession(token) {
    if (import.meta.env.DEV) {
        const session = await fetch(endpoint('loginUser'), { headers: { Authorization: 'Bearer ' + token } })
        if (!session.ok) return false
        await import(/* @vite-ignore */ '/src/' + 'main.js')
        return true
    }
    const responses = await Promise.all(['app.js', 'app.css'].map(file =>
        fetch(endpoint('ui/' + file), { headers: { Authorization: 'Bearer ' + token }, cache: 'no-store' })
    ))
    if (responses.some(r => r.status === 401)) return false
    if (responses.some(r => !r.ok)) throw new Error()
    const [script, css] = await Promise.all(responses.map(r => r.blob()))
    if (!/javascript/.test(script.type) || !css.type.startsWith('text/css')) throw new Error()
    document.documentElement.dataset.apiBase = apiBase
    const style = document.createElement('style')
    style.textContent = await css.text()
    document.head.append(style)
    const url = URL.createObjectURL(script)
    try {
        await import(/* @vite-ignore */ url)
    } finally {
        URL.revokeObjectURL(url)
    }
    return true
}

async function start() {
    const previewMode = new URLSearchParams(location.search).get('home-preview') === '1'
    let setup = false
    let home
    if (previewMode) {
        const payload = await new Promise(resolve => {
            const receive = event => {
                if (event.source !== parent || event.origin !== location.origin || event.data?.type !== 'home-preview') return
                window.removeEventListener('message', receive)
                resolve(event.data)
            }
            window.addEventListener('message', receive)
        })
        english = payload.language === 'en'
        loginTitle = t('登录', 'Sign in')
        document.documentElement.lang = english ? 'en' : 'zh-CN'
        document.documentElement.classList.toggle('dark', payload.dark)
        home = localizeHome(payload.content, english)
    } else {
        const token = localStorage.getItem('token')
        if (token && await openSession(token)) return
        localStorage.removeItem('token')
        localStorage.removeItem('docTitle')
        localStorage.removeItem('type')
        history.replaceState(null, '', location.pathname)
        const response = await fetch(endpoint('check'), { cache: 'no-store' })
        if (!response.ok) throw new Error()
        setup = (await response.json()).code === 201
        const homeResponse = await fetch(endpoint('homepage'), { cache: 'no-store' })
        if (!homeResponse.ok) throw new Error()
        home = localizeHome(await homeResponse.json(), english)
    }
    const title = setup ? t('设置管理员密码', 'Set administrator password') : loginTitle
    document.title = home.title || title
    const icon = path => `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="${path}"/></svg>`
    const field = (name, label, placeholder, autocomplete, path) => `
        <label for="${name}">${label}</label>
        <div class="field">
            ${icon(path)}
            <input id="${name}" name="${name}" placeholder="${placeholder}" autocomplete="${autocomplete}"
                type="${name === 'username' ? 'text' : 'password'}" required>
            ${name === 'password' ? '<button type="button" class="reveal"></button>' : ''}
        </div>`
    const lock = 'M6 10h12a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2M8 10V7a4 4 0 0 1 8 0v3m-4 4v3'
    root.innerHTML = `<main class="entry">
        <div class="entry-tools">
          <div class="language-host"></div>
          <button type="button" class="appearance"></button>
        </div>
        <form>
            <h1>${setup ? title : t('账号登录','Sign in')}</h1>
            ${setup ? '' : field('username',t('用户名','Username'),t('请输入用户名','Enter your username'),'username','M4 21v-2a6 6 0 0 1 6-6h4a6 6 0 0 1 6 6v2M16 7a4 4 0 1 1-8 0 4 4 0 1 1 8 0')}
            ${field('password',t('密码','Password'),t('请输入密码','Enter your password'), setup ? 'new-password' : 'current-password',lock)}
            ${setup ? field('confirm',t('确认密码','Confirm password'),t('请再次输入密码','Repeat your password'),'new-password',lock) : ''}
            <p role="alert"></p>
            <button type="submit">${setup ? t('保存', 'Save') : loginTitle}${icon('M4 12h16m-7-7 7 7-7 7')}</button>
        </form>
    </main>`
    // 标题保持纯文本，正文经过清理并在隔离文档中展示。
    if (!setup && home.title) root.querySelector('h1').textContent = home.title
    const sections = document.createElement('section')
    sections.className = 'public-sections'
    sections.setAttribute('aria-label', t('首页内容','Home content'))
    for (const item of (home.sections || []).filter(item => item.enabled !== false)) {
        const article = document.createElement('article')
        const heading = document.createElement('h2')
        const body = document.createElement('div')
        heading.textContent = item.title
        mountHomeBody(body, item.body, item.title)
        article.append(heading, body)
        sections.append(article)
    }
    if (!setup && sections.childElementCount) {
        root.querySelector('main').classList.add('with-content')
        root.querySelector('main').append(sections)
    }
    const form = root.querySelector('form')
    const error = form.querySelector('p')
    const button = form.querySelector('button[type=submit]')
    const reveal = form.querySelector('.reveal')
    const input = form.elements.password
    function showPassword(visible) {
        input.type = visible ? 'text' : 'password'
        reveal.setAttribute('aria-label', visible ? t('隐藏密码','Hide password') : t('显示密码','Show password'))
        reveal.innerHTML = icon('M2 12Q12 -4 22 12Q12 28 2 12M15 12a3 3 0 1 1-6 0 3 3 0 1 1 6 0' + (visible ? 'M3 3l18 18' : ''))
    }
    reveal.onclick = () => showPassword(input.type === 'password')
    showPassword(false)
    mountLanguagePicker(root.querySelector('.language-host'), english ? 'en' : 'zh', lang => {
        localStorage.setItem('language', lang)
        location.reload()
    })
    const appearance = root.querySelector('.appearance')
    function updateAppearance() {
        const dark = document.documentElement.classList.contains('dark')
        appearance.title = dark ? t('切换浅色模式','Switch to light mode') : t('切换深色模式','Switch to dark mode')
        appearance.setAttribute('aria-label', appearance.title)
        appearance.innerHTML = icon(dark
            ? 'M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5'
            : 'M21 13A9 9 0 1 1 11 3a8 8 0 0 0 10 10Z')
    }
    updateAppearance()
    appearance.onclick = () => {
        setDark(!document.documentElement.classList.contains('dark'))
        updateAppearance()
    }
    if (previewMode) {
        root.querySelector('.entry-tools').inert = true
        form.inert = true
        form.onsubmit = event => event.preventDefault()
        return
    }
    form.onsubmit = async event => {
        event.preventDefault()
        if (button.disabled) return
        const fields = new FormData(form)
        const password = fields.get('password')
        if (setup && (password.length < 5 || password !== fields.get('confirm'))) {
            error.textContent = t('密码至少 5 位，且两次输入需一致', 'Use matching passwords of at least 5 characters.')
            return
        }
        error.textContent = ''
        button.disabled = true
        try {
            const body = loginParameters(fields, sha224(password).toString(), setup)
            const result = await fetch(endpoint(setup ? 'register' : 'login'), { method: 'POST', body })
            if (result.status === 401) {
                error.textContent = t('用户名或密码错误', 'Invalid username or password')
                return
            }
            if (!result.ok) throw new Error()
            if (!setup) {
                const { token } = await result.json()
                if (!token) throw new Error()
                localStorage.setItem('token', token)
            }
            location.reload()
        } catch {
            error.textContent = failure
        } finally {
            button.disabled = false
        }
    }
}

start().catch(() => {
    root.innerHTML = '<main class="entry"><form><p role="alert"></p><button></button></form></main>'
    root.querySelector('p').textContent = failure
    root.querySelector('button').textContent = t('重试', 'Retry')
    root.querySelector('form').onsubmit = event => {
        event.preventDefault()
        localStorage.removeItem('token')
        location.reload()
    }
})
