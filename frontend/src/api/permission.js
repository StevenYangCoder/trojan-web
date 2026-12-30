import request from '@/utils/request'

// 结束当前浏览器会话。
export function logout() {
    return request.post('/auth/logout')
}
// 重置密码接口
export function resetPass(data) {
    return request.post('/auth/reset_pass', data)
}
// 获取请求用户名
export function loginUser() {
    return request.get('/auth/loginUser')
}
