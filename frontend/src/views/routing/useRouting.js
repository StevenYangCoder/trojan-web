import { reactive, onBeforeUnmount } from 'vue'
import { onBeforeRouteLeave, useRoute } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import * as api from '@/api/routing'
import { renameOutbound, outboundReferences } from '@/utils/routing-model.mjs'

export function useRouting() {
  const route = useRoute()
  const state = reactive({ policy: { proxies: [], rules: ['MATCH,DIRECT'] }, session: {}, users: [], username: '', version: 0, pending: false, loaded: false, loading: false, busy: false, dirty: false, error: '', message: '' })
  let generation = 0
  const fail = error => { state.error = error?.data?.message || error?.message || '请求失败，请稍后重试。' }
  const params = () => state.session.is_admin ? state.username : undefined
  const payload = () => ({ ...state.policy, version: state.version })
  const changed = () => { state.dirty = true; state.error = ''; state.message = '' }

  async function load() {
    const id = ++generation
    state.loading = true; state.loaded = false; state.error = ''; state.message = ''; state.dirty = false
    state.policy = { proxies: [], rules: ['MATCH,DIRECT'] }
    try {
      const result = await api.getRouting(params())
      if (id !== generation) return
      state.policy = result.policy; state.version = result.version; state.pending = result.pending; state.loaded = true
    } catch (error) { if (id === generation) fail(error) }
    finally { if (id === generation) state.loading = false }
  }

  async function initialize() {
    state.loading = true
    try {
      state.session = await api.routingSession()
      if (state.session.is_admin) {
        state.users = (await api.routingAccounts()).users
        const requested = route.query.username
        if (requested !== undefined && (typeof requested !== 'string' || !state.users.includes(requested))) throw new Error('该用户不存在，请返回用户管理重新选择。')
        state.username = requested || state.users[0] || ''
      } else state.username = state.session.username
      if (state.username) await load()
    } catch (error) { fail(error) }
    finally { state.loading = false }
  }

  async function reload() {
    if (state.dirty) {
      try { await ElMessageBox.confirm('重新加载会丢弃当前未保存的修改。', '重新加载', { type: 'warning' }) }
      catch { return }
    }
    await load()
  }

  function updateProxy(proxy, index) {
    if (index < 0) state.policy.proxies.push(proxy)
    else {
      const previous = state.policy.proxies[index].name
      state.policy.proxies[index] = proxy
      state.policy.rules = renameOutbound(state.policy.rules, previous, proxy.name)
    }
    changed()
  }

  function removeProxy(index) {
    const proxy = state.policy.proxies[index]
    const refs = outboundReferences(state.policy.rules, proxy.name)
    if (refs.length) { state.error = `节点仍被第 ${refs.join('、')} 条规则引用，请先修改这些规则。`; return }
    state.policy.proxies.splice(index, 1); changed()
  }

  async function submit(validateOnly = false) {
    state.busy = true; state.error = ''; state.message = ''
    try {
      const result = await (validateOnly ? api.validateRouting : api.saveRouting)(params(), payload())
      if (!validateOnly) {
        state.policy = result.policy; state.version = result.version; state.pending = result.pending; state.dirty = false
      }
      state.message = validateOnly ? '规则检查通过。' : '配置已保存，点击热更新后立即生效。'
    } catch (error) { fail(error) }
    finally { state.busy = false }
  }

  async function apply() {
    try { await ElMessageBox.confirm(`将热更新用户 ${state.username} 的已保存路由，该用户的旧连接会断开，新规则立即生效；其他用户不受影响。`, '热更新当前用户路由', { type: 'info', confirmButtonText: '确认热更新', cancelButtonText: '取消' }) }
    catch { return }
    state.busy = true; state.error = ''; state.message = ''
    try { await api.applyRouting(params()); state.pending = false; state.message = '当前用户路由已立即生效，该用户旧连接已断开，其他用户不受影响。' }
    catch (error) { fail(error) }
    finally { state.busy = false }
  }

  const beforeUnload = event => { if (state.dirty) { event.preventDefault(); event.returnValue = '' } }
  window.addEventListener('beforeunload', beforeUnload)
  onBeforeUnmount(() => { generation++; window.removeEventListener('beforeunload', beforeUnload); state.policy = { proxies: [], rules: [] } })
  onBeforeRouteLeave(async () => {
    if (!state.dirty) return true
    try { await ElMessageBox.confirm('离开后将丢弃未保存的路由设置。', '有未保存修改', { type: 'warning' }); return true }
    catch { return false }
  })
  return { state, initialize, load, reload, changed, updateProxy, removeProxy, submit, apply }
}
