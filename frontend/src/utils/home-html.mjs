import DOMPurify from 'dompurify'

// 保留 HTML 排版与样式，禁用脚本、表单及跨文档嵌入。
export function mountHomeBody(container, source, title = '') {
    if (!/<[a-z!][\s\S]*>/i.test(source || '')) {
        container.textContent = source
        container.className = 'home-plain'
        return () => {}
    }
    const frame = document.createElement('iframe')
    frame.title = title || '正文预览'
    frame.setAttribute('sandbox', 'allow-same-origin')
    frame.referrerPolicy = 'no-referrer'
    frame.style.cssText = 'width:100%;border:0;display:block;min-height:24px;'
    let resize
    const update = () => {
        const dark = document.documentElement.classList.contains('dark')
        const clean = DOMPurify.sanitize(source, {
            FORCE_BODY: true,
            USE_PROFILES: { html: true },
            ADD_TAGS: ['style'],
            FORBID_TAGS: ['form', 'input', 'button', 'textarea', 'select', 'iframe', 'object', 'embed', 'base', 'meta', 'link'],
            FORBID_ATTR: ['srcdoc', 'autofocus']
        })
        frame.srcdoc = `<!doctype html><html><head>
            <meta charset="utf-8">
            <meta name="referrer" content="no-referrer">
            <meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src https: data:; form-action 'none'; base-uri 'none'">
            <style>html{color-scheme:${dark ? 'dark' : 'light'}}body{margin:0;color:${dark ? '#a0aabc' : '#596476'};font:15px/1.9 system-ui,sans-serif;overflow-wrap:anywhere}img{max-width:100%;height:auto}a{color:${dark ? '#8ab0ff' : '#275ed3'}}*{box-sizing:border-box}</style>
            </head><body>${clean}</body></html>`
    }
    frame.onload = () => {
        resize?.disconnect()
        const body = frame.contentDocument?.body
        if (!body) return
        const measure = () => { frame.style.height = Math.min(2400, Math.max(24, Math.ceil(body.getBoundingClientRect().height))) + 'px' }
        resize = new ResizeObserver(measure)
        resize.observe(body)
        measure()
    }
    const theme = new MutationObserver(update)
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    container.replaceChildren(frame)
    update()
    return () => { resize?.disconnect(); theme.disconnect() }
}
