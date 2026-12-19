import request from '@/utils/request'

export const trafficSeries = (username, range, signal) => request.get('/trojan/user/traffic', { params: { username, range }, timeout: 12000, signal })
export const trafficMinutes = (username, range, cursor = 0, signal) => request.get('/trojan/user/traffic/minutes', { params: { username, range, cursor }, timeout: 12000, signal })
export const trafficSettings = () => request.get('/trojan/user/traffic/settings')
export const saveTrafficSettings = data => request.put('/trojan/user/traffic/settings', data)
