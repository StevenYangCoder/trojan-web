<template>
  <el-dialog v-model="visible" :title="$t('console.homeSettings')" width="min(760px,94vw)" append-to-body :close-on-click-modal="!busy">
    <el-radio-group v-model="editLanguage" class="content-language">
      <el-radio-button label="zh">中文内容</el-radio-button>
      <el-radio-button label="en">English content</el-radio-button>
    </el-radio-group>
    <el-form label-position="top" :disabled="busy" class="home-form">
      <el-form-item label="公开标题"><el-input v-model="draft[editLanguage==='en' ? 'title_en' : 'title']" maxlength="100" placeholder="留空时使用另一语言的标题" show-word-limit /></el-form-item>
      <section v-for="(item,index) in draft.sections" :key="index" class="home-section">
        <div class="section-tools">
          <b>板块 {{ index+1 }}</b>
          <el-switch v-model="item.enabled" active-text="显示" inactive-text="隐藏" />
          <el-button :disabled="index===0" @click="move(index,-1)" aria-label="上移板块">↑</el-button>
          <el-button :disabled="index===draft.sections.length-1" @click="move(index,1)" aria-label="下移板块">↓</el-button>
          <el-button type="danger" text @click="draft.sections.splice(index,1)">删除</el-button>
        </div>
        <el-form-item label="板块标题"><el-input v-model="item[editLanguage==='en' ? 'title_en' : 'title']" maxlength="100" /></el-form-item>
        <el-form-item label="正文（支持 HTML 和 CSS）"><el-input type="textarea" v-model="item[editLanguage==='en' ? 'body_en' : 'body']" :rows="8" maxlength="5000" placeholder="<div style=&quot;padding:20px;border:1px solid #64748b;border-radius:12px&quot;><h3>公告</h3><p>这里填写内容</p></div>" show-word-limit /></el-form-item>
      </section>
      <el-button :disabled="draft.sections.length>=20" @click="draft.sections.push({title:'',title_en:'',body:'',body_en:'',enabled:true})">添加文字板块</el-button>
    </el-form>
    <template #footer><el-button :disabled="busy" @click="visible=false">取消</el-button><el-button type="primary" :loading="busy" @click="review=true">保存并生效</el-button></template>
  </el-dialog>
  <el-dialog v-model="review" title="首页实际预览" fullscreen append-to-body destroy-on-close :close-on-click-modal="!busy" :close-on-press-escape="!busy" :show-close="!busy">
    <div class="preview-toolbar">
      <el-radio-group v-model="previewLanguage"><el-radio-button label="zh">中文</el-radio-button><el-radio-button label="en">English</el-radio-button></el-radio-group>
      <el-radio-group v-model="previewDevice"><el-radio-button label="desktop">桌面</el-radio-button><el-radio-button label="mobile">手机</el-radio-button></el-radio-group>
      <el-switch v-model="previewDark" active-text="深色" inactive-text="浅色" />
      <span>未保存草稿 · 登录表单仅展示</span>
    </div>
    <div class="page-preview">
      <iframe v-if="review" :key="previewLanguage+previewDevice+previewDark" ref="previewFrame" :class="{phone:previewDevice==='mobile'}"
        :src="previewURL" title="首页实际预览" @load="sendPreview" />
    </div>
    <template #footer>
      <el-button :disabled="busy" @click="review=false">返回编辑</el-button>
      <el-button type="primary" :loading="busy" @click="save">确认保存并生效</el-button>
    </template>
  </el-dialog>
</template>
<script setup>
import { ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import request from '@/utils/request'
const editLanguage=ref('zh'), previewLanguage=ref('zh'), review=ref(false)
const previewDevice=ref('desktop'), previewDark=ref(document.documentElement.classList.contains('dark')), previewFrame=ref()
const previewURL = new URL('?home-preview=1', location.href)
previewURL.hash = ''
function sendPreview() {
    previewFrame.value?.contentWindow?.postMessage({
        type:'home-preview', content:JSON.parse(JSON.stringify(draft.value)),
        language:previewLanguage.value, dark:previewDark.value
    }, location.origin)
}
watch(review,value=>{
    if(value) {
        previewLanguage.value=editLanguage.value
        previewDark.value=document.documentElement.classList.contains('dark')
    }
})
const visible=ref(false), busy=ref(false), draft=ref({title:'',sections:[]})
async function open() {
  try { draft.value=await request.get('/common/homepage'); visible.value=true } catch { /* 请求层显示错误。 */ }
}
function move(index,by) {
  const list=draft.value.sections
  ;[list[index],list[index+by]]=[list[index+by],list[index]]
}
async function save() {
  if(busy.value)return
  busy.value=true
  try { await request.put('/common/homepage',draft.value); ElMessage.success('首页已更新'); review.value=false; visible.value=false } catch { /* 请求层显示错误。 */ } finally { busy.value=false }
}
defineExpose({open})
</script>
<style scoped>
.home-form { margin-top:22px; }
.home-section { border-top:1px solid var(--line); padding-top:20px; margin-top:24px; }
.section-tools { display:flex; align-items:center; flex-wrap:wrap; gap:8px; margin-bottom:20px; }
.section-tools b { margin-right:auto; }
.section-tools .el-button { margin:0; }
</style>

<style scoped>
.preview-toolbar { display:flex;align-items:center;gap:20px;flex-wrap:wrap;margin-bottom:16px; }
.preview-toolbar span { font-size:13px;color:var(--muted); }
.page-preview { background:var(--el-fill-color);padding:12px;overflow:auto; }
.page-preview iframe { display:block;width:100%;height:calc(100dvh - 210px);min-height:420px;border:1px solid var(--line);background:var(--canvas);margin:auto; }
.page-preview iframe.phone { width:390px;max-width:100%; }
</style>
