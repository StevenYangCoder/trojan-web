import request from '@/utils/request'

export const routingSession = () => request.get('/trojan/user/routing/session')
export const routingAccounts = () => request.get('/trojan/user/routing/accounts')
export const getRouting = username => request.get('/trojan/user/routing', { params: { username } })
export const saveRouting = (username, data) => request.put('/trojan/user/routing', data, { params: { username } })
export const validateRouting = (username, data) => request.post('/trojan/user/routing/validate', data, { params: { username } })
export const applyRouting = () => request.post('/trojan/user/routing/apply', {}, { timeout: 40000 })
