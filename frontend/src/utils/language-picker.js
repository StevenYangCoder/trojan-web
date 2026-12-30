import './language-picker.css'

// 登录页与控制台共享语言选择器，保持入口、选中状态和键盘操作一致。
export function mountLanguagePicker(host, language, change) {
    const english = language === 'en'
    const details = document.createElement('details')
    details.className = 'locale-picker'
    details.innerHTML = `<summary aria-label="${english ? 'Change language' : '切换语言'}">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/></svg>
        <span>${english ? 'EN' : '中文'}</span>
        <svg class="locale-chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m7 10 5 5 5-5"/></svg>
    </summary>
    <div class="locale-menu">
      <div class="locale-caption">Language / 语言</div>
      <button type="button" data-language="zh" aria-pressed="${!english}"><span class="locale-code">中</span><span>简体中文<small>Chinese</small></span><span class="locale-check">${!english ? '✓' : ''}</span></button>
      <button type="button" data-language="en" aria-pressed="${english}"><span class="locale-code">EN</span><span>English<small>英语</small></span><span class="locale-check">${english ? '✓' : ''}</span></button>
    </div>`
    details.querySelectorAll('button').forEach(button => {
        button.onclick = () => {
            details.open = false
            details.querySelector('summary').focus()
            if (button.dataset.language !== language) change(button.dataset.language)
        }
    })
    const events = new AbortController()
    document.addEventListener('click', event => {
        if (!details.contains(event.target)) details.open = false
    }, { signal: events.signal })
    details.onkeydown = event => {
        if (event.key === 'Escape') {
            details.open = false
            details.querySelector('summary').focus()
        }
        if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
            event.preventDefault()
            details.open = true
            const buttons = [...details.querySelectorAll('button')]
            const current = buttons.indexOf(document.activeElement)
            buttons[(current + (event.key === 'ArrowDown' ? 1 : -1) + buttons.length) % buttons.length].focus()
        }
    }
    host.replaceChildren(details)
    return () => events.abort()
}
