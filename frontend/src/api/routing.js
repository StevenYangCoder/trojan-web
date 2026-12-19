import request from '@/utils/request'

export const routingSession = () => request.get('/trojan/user/routing/session')
export const routingAccounts = () => request.get('/trojan/user/routing/accounts')
export const getRouting = username => request.get('/trojan/user/routing', { params: { username } })
export const saveRouting = (username, data) => request.put('/trojan/user/routing', data, { params: { username } })
export const validateRouting = (username, data) => request.post('/trojan/user/routing/validate', data, { params: { username } })
export const applyRouting = username => request.post('/trojan/user/routing/apply', {}, { params: { username }, timeout: 12000 })

export const testRoutingProxy = (username, proxy, signal) => request.post('/trojan/user/routing/test-proxy', { proxy }, { params: { username }, timeout: 25000, signal })

export const commitRouting = (username, data) => request.post('/trojan/user/routing/commit', data, { params: { username }, timeout: 35000 })
