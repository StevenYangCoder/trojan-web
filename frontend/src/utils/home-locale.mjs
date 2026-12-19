// 兼容旧字段，缺失翻译时逐项回退到另一语言，保持板块顺序和可见性。
export function homeText(value, english, key) {
    const primary=english ? value[key + '_en'] : value[key]
    const alternate=english ? value[key] : value[key + '_en']
    return typeof primary === 'string' && primary.trim() ? primary : alternate || ''
}
export function localizeHome(home, english) {
    return {
        title:homeText(home,english,'title'),
        sections:(home.sections || []).map(item=>({
            ...item,
            title:homeText(item,english,'title'),
            body:homeText(item,english,'body')
        }))
    }
}
