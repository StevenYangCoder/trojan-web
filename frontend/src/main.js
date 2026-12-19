import { createApp } from 'vue'
import App from '@/App'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'nprogress/nprogress.css'
import '@/styles/index.scss' // global css
import store from '@/store/index'
import router from '@/router/index'
import i18n from './lang/index' // internationalization
import 'virtual:svg-icons-register'
import SvgIcon from '@/components/SvgIcon'// svg组件
import '@/icons'

const whiteList = ['/login', '/register']
router.beforeEach(async (to) => {
    if (!store.state.UserToken) return whiteList.includes(to.path) ? true : '/login'
    try {
        if (store.state.isAdmin === null) await store.dispatch('loginUser')
    } catch { store.commit('LOGIN_OUT'); return '/login' }
    if (to.path === '/login') return store.state.isAdmin ? '/dashboard' : '/user'
    if (!store.state.isAdmin && (to.path === '/dashboard' || to.path === '/trojan')) return '/user'
    return true
})

createApp(App).use(ElementPlus).use(router).use(store).use(i18n).component('svg-icon', SvgIcon).mount('#app')
