import test from 'node:test'
import assert from 'node:assert/strict'
import { JSDOM } from 'jsdom'

test('公开 HTML 保留样式，清理执行内容并隔离正文', async () => {
    const dom=new JSDOM('<!doctype html><html><body></body></html>',{url:'https://example.test'})
    globalThis.window=dom.window
    globalThis.document=dom.window.document
    globalThis.MutationObserver=dom.window.MutationObserver
    const { mountHomeBody }=await import('../src/utils/home-html.mjs')
    const host=document.createElement('div')
    document.body.append(host)
    const stop=mountHomeBody(host, '<style>.box{color:red}</style><div class="box" style="padding:20px" onclick="alert(1)">Hello</div><img src="x" onerror="alert(1)"><script>alert(2)</script><iframe srcdoc="bad"></iframe><a href="javascript:alert(3)">link</a>')
    const frame=host.querySelector('iframe')
    assert.equal(frame.getAttribute('sandbox'),'allow-same-origin')
    assert.match(frame.srcdoc,/style="padding:20px"/)
    assert.match(frame.srcdoc,/\.box\{color:red\}/)
    assert.match(frame.srcdoc,/script-src 'none'/)
    assert.doesNotMatch(frame.srcdoc,/onclick|onerror|javascript:|<script|<iframe/i)
    assert.equal(host.querySelector('script'),null)
    stop()
    const plain=document.createElement('div')
    mountHomeBody(plain,'普通文字\n第二行')
    assert.equal(plain.textContent,'普通文字\n第二行')
    assert.equal(plain.querySelector('iframe'),null)
    dom.window.close()
})
