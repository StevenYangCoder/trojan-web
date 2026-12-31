<template>
  <el-dialog v-model="visible" :title="$t('navbar.importExport')" width="min(600px,94vw)" append-to-body class="transfer-dialog" :close-on-click-modal="!busy" :close-on-press-escape="!busy" :show-close="!busy">
    <p class="transfer-intro">{{ text('在本地文件与当前服务之间迁移用户数据。','Transfer user records between a CSV file and this server.') }}</p>
    <section class="transfer-export">
      <div class="transfer-symbol"><el-icon><Download /></el-icon></div>
      <div class="transfer-copy">
        <h3>{{ text('导出用户','Export users') }}</h3>
        <p>{{ text('下载当前用户记录，保存为 CSV 文件。','Download current user records as a CSV file.') }}</p>
      </div>
      <el-button :icon="Download" :disabled="busy" @click="download">{{ text('导出 CSV','Export CSV') }}</el-button>
    </section>
    <section class="transfer-import">
      <div class="transfer-heading">
        <h3>{{ text('导入用户','Import users') }}</h3>
        <span class="format">CSV</span>
      </div>
      <p>{{ text('使用本系统导出的 CSV 文件恢复用户记录。','Restore user records using a CSV exported by this system.') }}</p>
      <el-upload ref="uploader" drag accept=".csv" :action="apiURL('/trojan/import')" :headers="headers" :disabled="busy" :show-file-list="false" :before-upload="beforeUpload" :on-success="uploaded" :on-error="failed">
        <el-icon class="upload-symbol"><UploadFilled /></el-icon>
        <strong>{{ busy ? text('正在导入…','Importing…') : text('将文件拖到这里，或点击选择','Drop a file here, or click to browse') }}</strong>
        <span>{{ text('仅支持 .csv 文件','CSV files only') }}</span>
      </el-upload>
      <div class="transfer-warning"><el-icon><Warning /></el-icon><span>{{ text('导入会替换现有用户，请先导出备份。','Import replaces existing users. Export a backup first.') }}</span></div>
      <el-alert v-if="result" :title="result" :type="resultType" :closable="false" show-icon />
    </section>
    <template #footer><el-button :disabled="busy" @click="visible=false">{{ text('关闭','Close') }}</el-button></template>
  </el-dialog>
</template>
<script setup>
import { ref, computed, watch } from 'vue'
import i18n from '@/lang'
import { useStore } from 'vuex'
import { ElMessageBox } from 'element-plus'
import { Download, UploadFilled, Warning } from '@element-plus/icons-vue'
import { apiURL } from '@/utils/endpoints.mjs'
const props=defineProps({modelValue:Boolean})
const emit=defineEmits(['update:modelValue'])
const visible=computed({get:()=>props.modelValue,set:value=>emit('update:modelValue',value)})
const store=useStore()
const busy=ref(false), result=ref(''), resultType=ref('success'), uploader=ref()
const text=(zh,en)=>i18n.global.locale.startsWith('en') ? en : zh
const headers=computed(()=>({Authorization:'Bearer '+store.state.UserToken}))
watch(visible,opened=>{if(opened){result.value='';uploader.value?.clearFiles()}})
function download() {
    window.open(apiURL('/trojan/export')+'?token='+encodeURIComponent(store.state.UserToken),'_blank','noopener')
}
async function beforeUpload(file) {
    if(busy.value)return false
    result.value=''
    if(!file.name.toLowerCase().endsWith('.csv')) {
        resultType.value='error';result.value=text('请选择 CSV 文件。','Please choose a CSV file.');return false
    }
    busy.value=true
    try {
        await ElMessageBox.confirm(text('导入将替换当前全部用户记录。确认已导出备份，并继续导入？','Import will replace all current user records. Confirm that you have a backup and want to continue.'),text('确认替换用户','Replace users'),{type:'warning',confirmButtonText:text('确认导入','Import'),cancelButtonText:text('取消','Cancel')})
        return true
    } catch { busy.value=false;return false }
}
function uploaded(response) {
    busy.value=false
    resultType.value=response.Msg==='success' ? 'success' : 'error'
    result.value=response.Msg==='success' ? text('导入完成，请刷新用户列表查看。','Import complete. Refresh the user list to view changes.') : response.Msg || text('导入失败，请检查文件。','Import failed. Please check the file.')
    uploader.value?.clearFiles()
}
function failed() {
    busy.value=false;resultType.value='error';result.value=text('上传失败，请检查连接和登录状态后重试。','Upload failed. Check your connection and sign-in status, then retry.')
}
</script>
<style>
.transfer-dialog .el-dialog__body { padding-top:4px; }
.transfer-intro { margin:0 0 26px;color:var(--muted);font-size:13px;line-height:1.7; }
.transfer-dialog h3 { margin:0;font-size:15px;font-weight:600; }
.transfer-dialog section p { color:var(--muted);font-size:13px;line-height:1.7;margin:6px 0 0; }
.transfer-export { display:flex;align-items:center;gap:14px;padding-bottom:26px;border-bottom:1px solid var(--line); }
.transfer-symbol { flex:none;display:grid;place-items:center;width:42px;height:42px;border:1px solid var(--line);border-radius:11px;background:var(--subtle);color:var(--ink);font-size:21px; }
.transfer-copy { flex:1; }
.transfer-import { margin-top:26px; }
.transfer-heading { display:flex;align-items:center;gap:9px; }
.transfer-heading .format { border:1px solid var(--line);border-radius:5px;padding:1px 5px;font:10px/1.5 ui-monospace,monospace;color:var(--muted); }
.transfer-dialog .el-upload { width:100%;margin-top:18px; }
.transfer-dialog .el-upload-dragger { padding:28px 16px;border:1px dashed var(--el-border-color);background:var(--subtle);border-radius:10px; }
.transfer-dialog .el-upload-dragger:hover { border-color:var(--up); }
.transfer-dialog .upload-symbol { font-size:30px;color:var(--muted);margin-bottom:12px; }
.transfer-dialog .el-upload-dragger strong { display:block;font-size:13px;font-weight:500;color:var(--ink); }
.transfer-dialog .el-upload-dragger span { display:block;font-size:12px;color:var(--muted);margin-top:7px; }
.transfer-warning { display:flex;align-items:flex-start;gap:8px;margin:14px 0;color:var(--muted);font-size:12px;line-height:1.6; }
.transfer-warning .el-icon { margin-top:2px;flex:none; }
@media(max-width:540px) { .transfer-export { flex-wrap:wrap; } .transfer-export .el-button { margin-left:56px; } }
</style>
