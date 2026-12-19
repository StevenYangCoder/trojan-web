<template>
  <div class="app-container routing-page" v-loading="state.loading">
    <header class="routing-header"><div><h1>出站与路由</h1><p>为不同目标选择出口，按顺序匹配 Clash 风格规则。</p></div><div><el-button @click="router.push('/user')">返回用户管理</el-button><el-button :disabled="state.busy || !state.username" @click="reload">重新加载</el-button><el-button type="primary" :loading="state.busy" :disabled="!state.dirty || !state.loaded" @click="submit(false)">保存设置</el-button></div></header>
    <div class="settings-bar">
      <el-tag :type="state.dirty || state.pending ? 'warning' : 'success'">{{ state.dirty ? '有未保存修改' : state.pending ? '待热更新' : '设置已同步' }}</el-tag>
      <el-tag v-if="state.username" type="info">用户：{{ state.username }}</el-tag>
      <el-button :disabled="!state.pending || state.dirty || state.busy || !state.session.hot_reload_supported" @click="apply">热更新当前用户</el-button>
    </div>
    <el-alert v-if="state.session.engine_message" :title="state.session.engine_message" type="warning" :closable="false" show-icon />
    <el-alert v-if="state.error" :title="state.error" type="error" :closable="false" show-icon />
    <el-alert v-if="state.message" :title="state.message" type="success" :closable="false" show-icon />
    <el-empty v-if="!state.username && !state.loading" description="暂无代理用户，请先通过用户管理创建账号。" />
    <el-form v-if="state.loaded" :disabled="state.busy" label-position="top">
      <el-card shadow="never">
        <template #header><div class="panel-header"><h2>出站节点 <small>{{ state.policy.proxies.length }}</small></h2><el-button :disabled="state.policy.proxies.length >= 64" @click="edit(-1)">添加节点</el-button></div></template>
        <el-table v-if="state.policy.proxies.length" :data="state.policy.proxies">
          <el-table-column prop="name" label="名称" min-width="100" />
          <el-table-column label="代理地址" min-width="180"><template #default="{ row }"><code>{{ row.server }}:{{ row.port }}</code></template></el-table-column>
          <el-table-column label="UDP" width="90"><template #default="{ row }"><el-tag :type="row.udp ? 'success' : 'info'">{{ row.udp ? '已启用' : '未开启' }}</el-tag></template></el-table-column>
          <el-table-column label="操作" width="140"><template #default="{ $index }"><el-button link type="primary" @click="edit($index)">编辑</el-button><el-button link type="danger" @click="removeProxy($index)">删除</el-button></template></el-table-column>
        </el-table>
        <el-empty v-else description="没有出站节点时，默认从当前服务器直连目标。" :image-size="64" />
      </el-card>
      <el-card shadow="never">
        <template #header><div class="panel-header"><h2>路由规则</h2><el-button @click="submit(true)">检查规则</el-button></div></template>
        <RuleEditor :key="state.username" :rules="state.policy.rules" :proxies="state.policy.proxies" :disabled="state.busy" @update="updateRules" />
      </el-card>
    </el-form>
    <p class="routing-note">保存后可热更新当前用户路由并立即生效；该用户旧连接会断开，其他用户的连接不受影响。用户标识仅用于服务端选路，不会加入目标请求。</p>
    <ProxyEditor :username="state.username" v-model="editorVisible" :index="editorIndex" :proxy="state.policy.proxies[editorIndex]" :proxies="state.policy.proxies" @save="updateProxy" />
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import ProxyEditor from './ProxyEditor.vue'
import RuleEditor from './RuleEditor.vue'
import { useRouting } from './useRouting'
const router = useRouter()
const { state, initialize, reload, changed, updateProxy, removeProxy, submit, apply } = useRouting()
const editorVisible = ref(false), editorIndex = ref(-1)
function edit(index) { editorIndex.value = index; editorVisible.value = true }
function updateRules(rules) { state.policy.rules = rules; changed() }
onMounted(initialize)
</script>

<style scoped>
.routing-page { max-width: 1280px; }
.routing-header, .panel-header { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
.routing-header { margin-bottom: 24px; } h1 { font-size: 24px; margin: 0 0 8px; } h2 { margin: 0; font-size: 17px; }
.routing-header p, .routing-note { color: #606266; font-size: 13px; line-height: 1.7; }
.settings-bar { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-bottom: 16px; }
.settings-bar .el-select { width: 200px; } .el-card, .el-alert { margin-bottom: 20px; } small { color: #909399; margin-left: 8px; }
@media (max-width: 600px) { .routing-header { flex-direction: column; align-items: flex-start; } .routing-page { padding: 16px; } }
</style>
