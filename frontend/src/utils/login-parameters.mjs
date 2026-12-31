// 初始化只提交密码；登录只使用用户实际填写的账号，不注入默认值。
export function loginParameters(fields, password, setup) {
    const body = new URLSearchParams({ password })
    if (!setup) body.set('username', fields.get('username') || '')
    return body
}
