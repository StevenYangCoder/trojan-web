import { reactive, onBeforeUnmount } from 'vue'
import { onBeforeRouteLeave, useRoute } from 'vue-router'
import * as api from '@/api/routing'
import { renameOutbound, outboundReferences } from '@/utils/routing-model.mjs'

export function useRouting() {
  const route = useRoute()
  const state = reactive({ policy: { proxies: [], rules: ['MATCH,DIRECT'] }, session: {}, users: [], username: '', version: 0, pending: false, loaded: false, loading: false, busy: false, error: '', message: '' })
  let generation = 0
  const fail = error => { state.error = error?.data?.message || error?.message || '请求失败，请稍后重试。' }
  const params = () => state.session.is_admin ? state.username : undefined
  const clonePolicy = () => JSON.parse(JSON.stringify(state.policy))
  const accept = result => { state.policy = result.policy; state.version = result.version; state.pending = result.pending }

  async function load() {
    const id = ++generation
    state.loading = true; state.loaded = false; state.error = ''; state.message = ''
    state.policy = { proxies: [], rules: ['MATCH,DIRECT'] }
    try {
      const result = await api.getRouting(params())
      if (id !== generation) return
      accept(result); state.loaded = true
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

  async function persist(policy) {
    if (state.busy) throw new Error('正在处理上一次修改，请稍候。')
    state.busy = true; state.error = ''; state.message = ''
    try {
      const result = await api.commitRouting(params(), { ...policy, version: state.version })
      accept(result)
      state.message = '修改已保存并立即生效，当前用户旧连接已断开，其他用户不受影响。'
      return true
    } catch (error) { fail(error); throw error }
    finally { state.busy = false }
  }

  async function updateProxy(proxy, index) {
    const policy = clonePolicy()
    if (index < 0) policy.proxies.push(proxy)
    else {
      const previous = policy.proxies[index].name
      policy.proxies[index] = proxy
      policy.rules = renameOutbound(policy.rules, previous, proxy.name)
    }
    return persist(policy)
  }

  async function removeProxy(index) {
    const proxy = state.policy.proxies[index]
    const refs = outboundReferences(state.policy.rules, proxy.name)
    if (refs.length) { state.error = `节点仍被第 ${refs.join('、')} 条规则引用，请先修改这些规则。`; return }
    const policy = clonePolicy()
    policy.proxies.splice(index, 1)
    try { await persist(policy) } catch { /* 保留原有列表，错误已显示。 */ }
  }

  async function updateRules(rules) {
    const policy = clonePolicy(); policy.rules = rules
    try { await persist(policy) } catch { /* 保留原有规则，错误已显示。 */ }
  }

  async function validate() {
    state.error = ''; state.message = ''
    try { await api.validateRouting(params(), state.policy); state.message = '规则检查通过。' }
    catch (error) { fail(error) }
  }

  const beforeUnload = event => { if (state.busy) { event.preventDefault(); event.returnValue = '' } }
  window.addEventListener('beforeunload', beforeUnload)
  onBeforeUnmount(() => { generation++; window.removeEventListener('beforeunload', beforeUnload); state.policy = { proxies: [], rules: [] } })
  onBeforeRouteLeave(() => !state.busy)
  return { state, initialize, reload: load, updateRules, updateProxy, removeProxy, validate }
}
