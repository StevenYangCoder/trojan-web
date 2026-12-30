import test from 'node:test'
import assert from 'node:assert/strict'
import { localizeHome } from '../src/utils/home-locale.mjs'
test('首页按语言选择标题及HTML正文，缺少翻译时逐项回退',()=>{
 const home={title:'中文',title_en:'English',sections:[{title:'公告',body:'<p>内容</p>',body_en:'<b>Content</b>'}]}
 const en=localizeHome(home,true)
 assert.equal(en.title,'English')
 assert.equal(en.sections[0].title,'公告')
 assert.equal(en.sections[0].body,'<b>Content</b>')
 assert.equal(localizeHome(home,false).sections[0].body,'<p>内容</p>')
 assert.equal(localizeHome({title:'旧标题',sections:[{body:'旧正文'}]},true).sections[0].body,'旧正文')
 assert.equal(localizeHome({title:' ',title_en:'Fallback'},false).title,'Fallback')
 assert.equal(home.sections[0].body,'<p>内容</p>')
})
