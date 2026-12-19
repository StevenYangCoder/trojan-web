import axios from 'axios'
import store from '@/store/index.js'
import { ElMessage } from 'element-plus'
import NProgress from 'nprogress'
import i18n from '@/lang'
import { apiBase } from './endpoints.mjs'

NProgress.configure({ showSpinner: false })
const instance = axios.create({ timeout: 8000, baseURL: apiBase })
instance.interceptors.request.use(config => {
    if (store.state.nprogress && config.url !== '/auth/loginUser') NProgress.start()
    if (store.state.UserToken) config.headers.Authorization = `Bearer ${store.state.UserToken}`
    return config
})
instance.interceptors.response.use(response => {
    NProgress.done()
    return response.data
}, error => {
    NProgress.done()
    if (axios.isCancel(error)) return Promise.reject(error)
    const response = error.response
    if (response?.status === 401) {
        store.commit('LOGIN_OUT')
        if (error.config?.url !== '/auth/login') window.location.hash = '#/login'
    }
    if (!store.state.noerror) ElMessage.error(response?.data?.message || response?.data?.Msg || i18n.global.t('request.connectError'))
    return Promise.reject(response || error)
})
export default instance
