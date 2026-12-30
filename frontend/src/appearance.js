// 登录入口与控制台共享外观偏好，不依赖管理端组件。
const html = document.documentElement
export function setDark(dark) {
    html.classList.toggle('dark', dark)
    localStorage.setItem('appearance', dark ? 'dark' : 'light')
}
html.classList.toggle('dark', localStorage.getItem('appearance') !== 'light')
