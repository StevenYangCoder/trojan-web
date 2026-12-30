import request from '@/utils/request'

export const trafficSeries = (username, range) => request.get('/trojan/user/traffic', { params: { username, range }, timeout: 12000 })
export const trafficMinutes = (username, range, cursor = 0) => request.get('/trojan/user/traffic/minutes', { params: { username, range, cursor }, timeout: 12000 })
export const trafficSettings = () => request.get('/trojan/user/traffic/settings')
export const saveTrafficSettings = data => request.put('/trojan/user/traffic/settings', data)
