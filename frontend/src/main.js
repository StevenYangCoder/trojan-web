import { homeText } from '@/utils/home-locale.mjs'
import { createApp } from 'vue'
import App from '@/App'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import 'nprogress/nprogress.css'
import '@/styles/index.scss' // global css
import store from '@/store/index'
import router from '@/router/index'
import i18n from './lang/index' // internationalization
import 'virtual:svg-icons-register'
import SvgIcon from '@/components/SvgIcon'// svg组件

router.beforeEach(async (to) => {
    if (!store.state.UserToken) {
        location.reload()
        return false
    }
    if (store.state.isAdmin === null) {
        const result = await store.dispatch('loginUser')
        document.title = homeText(result.data, i18n.global.locale.startsWith('en'), 'title') || i18n.global.t('console.title')
        store.commit('SET_TITLE', document.title)
    }
    if (to.path === '/login' || to.path === '/register') return store.state.isAdmin ? '/dashboard' : '/user'
    if (!store.state.isAdmin && (to.path === '/dashboard' || to.path === '/trojan')) return '/user'
    return true
})

createApp(App).use(ElementPlus).use(router).use(store).use(i18n).component('svg-icon', SvgIcon).mount('#app')
