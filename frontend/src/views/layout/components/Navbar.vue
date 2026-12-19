<template>
  <div class="navbar">
    <span class="console-title">{{ docTitle || $t('console.title') }}</span>
    <nav class="top-nav" :aria-label="$t('console.navigation')">
      <router-link v-if="isAdmin" to="/dashboard"><el-icon><Grid /></el-icon>{{ $t('route.dashboard') }}</router-link>
      <router-link v-if="isAdmin" to="/trojan/"><el-icon><Monitor /></el-icon>{{ $t('route.trojan') }}</router-link>
      <router-link to="/user/" :class="{ current: $route.meta.activeMenu === '/user/' }"><el-icon><User /></el-icon>{{ $t('route.user') }}</router-link>
    </nav>
    <hamburger :is-active="sidebar.opened" class="hamburger-container" @toggleClick="toggleSideBar" />

    <breadcrumb class="breadcrumb-container" />

    <div class="right-menu">
        <LanguagePicker :language="$i18n.locale" @change="handleSetLanguage" />
        <el-button text circle :icon="dark ? Sunny : Moon" :title="appearanceLabel" :aria-label="appearanceLabel" @click="toggleTheme" />
        <div>
            <el-dropdown trigger="click" popper-class="settings-menu">
                <el-button class="settings-trigger" :aria-label="$t('console.settings')" :icon="Setting" text>
                    <span>{{ $t('console.settings') }}</span><el-icon><ArrowDown /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <template v-if="isAdmin">
                      <el-dropdown-item :icon="House" @click="$refs.homeSettings.open()">{{ $t('console.homeSettings') }}</el-dropdown-item>
                      <el-dropdown-item :icon="Setting" @click="$refs.publicSettings.open()">{{ $t('navbar.publicSettings') }}</el-dropdown-item>
                      <el-dropdown-item :icon="Lock" @click="dialogVisible=true">{{ $t('navbar.password') }}</el-dropdown-item>
                      <el-dropdown-item :icon="Document" @click="getRules(); rulesVisible=true">{{ $t('navbar.clashRules') }}</el-dropdown-item>
                      <el-dropdown-item :icon="Upload" @click="importExportVisible=true">{{ $t('navbar.importExport') }}</el-dropdown-item>
                      <el-dropdown-item :icon="Calendar" @click="getResetDay(); resetDayVisible=true">{{ $t('navbar.resetDay') }}</el-dropdown-item>
                    </template>
                    <el-dropdown-item :icon="InfoFilled" :divided="isAdmin" @click="systemVersion(); versionVisible=true">{{ $t('navbar.version') }}</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
            </el-dropdown>
            <HomeSettings v-if="isAdmin" ref="homeSettings" />
            <PublicSettings v-if="isAdmin" ref="publicSettings" />
            <el-dialog :modal="false" :title="$t('navbar.changeTitle')" v-model="loginVisible" :width="dialogWidth">
                <el-input type="text" v-model="title" :placeholder="$t('navbar.inputTitle')" @keyup.enter="handleLoginInfo"/>
                <template #footer>
                    <span class="dialog-footer">
                        <el-button @click="loginVisible = false">{{ $t('cancel') }}</el-button>
                        <el-button type="primary" @click="handleLoginInfo()">{{ $t('ok') }}</el-button>
                    </span>
                </template>
            </el-dialog>
            <el-dialog class="ruleDialog" :modal="false" :title="$t('navbar.changeRules')" v-model="rulesVisible" :width="clashDialogWidth" :show-close="false">
                <el-input type="textarea" v-model="rules" :rows="12" :placeholder="$t('navbar.inputTitle')"/>
                <template #footer>
                    <span class="dialog-footer">
                        <el-button @click="rulesVisible = false">{{ $t('cancel') }}</el-button>
                        <el-button @click="resetClashRules()">{{ $t('reset') }}</el-button>
                        <el-button type="primary" @click="handleClashRules()">{{ $t('ok') }}</el-button>
                    </span>
                </template>
            </el-dialog>
            <el-dialog :modal="false" :title="$t('navbar.versionTitle')" v-model="versionVisible" :width="dialogWidth">
                <p> version: {{ versionList.version }} </p>
                <p> gitVersion: {{ versionList.gitVersion.slice(0,7) }} </p>
                <p> buildDate: {{ versionList.buildDate }} </p>
                <p> goVersion: {{ versionList.goVersion }} </p>
                <template #footer>
                    <span class="dialog-footer">
                        <el-button type="primary" @click="versionVisible = false">{{ $t('ok') }}</el-button>
                    </span>
                </template>
            </el-dialog>
            <el-dialog :modal="false" :title="$t('navbar.resetTitle')" v-model="resetDayVisible" :width="dialogWidth">
                <el-tooltip effect="dark" :content="$t('navbar.meanClose')" placement="top">
                    <el-input-number size="small" v-model="resetDay" :min=0 :max=31></el-input-number>
                </el-tooltip>
                <template #footer>
                    <span class="dialog-footer">
                        <el-button @click="resetDayVisible = false">{{ $t('cancel') }}</el-button>
                        <el-button type="primary" @click="handleResetDay()">{{ $t('ok') }}</el-button>
                    </span>
                </template>
            </el-dialog>
            <el-dialog :modal="false" :title="$t('navbar.importExport')" v-model="importExportVisible" :width="dialogWidth">
                <el-tooltip effect="dark" :content="$t('navbar.exportTip')" placement="top">
                    <el-button type="primary" @click="downloadCsv(); importExportVisible=false">{{ $t('navbar.exportCsv') }}</el-button>
                </el-tooltip>
                <el-tooltip effect="dark" :content="$t('navbar.importTip')" placement="top">
                    <el-upload accept=".csv" :action="uploadUrl" :on-success="uploadSuccess">
                        <el-button type="primary">{{ $t('navbar.importCsv') }}</el-button>
                    </el-upload>
                </el-tooltip>
            </el-dialog>
            <el-dialog :modal="false" :title="$t('navbar.passwordTitle')" v-model="dialogVisible" :width="dialogWidth">
                <el-form :model="form" :rules="registerRules" ref="form" label-position="left">
                    <el-form-item prop="password1">
                        <el-input name="password1" :type="pwdType" v-model="form.password1" :placeholder="$t('inputPass')" show-password/>
                    </el-form-item>
                    <el-form-item prop="password2">
                        <el-input name="password2" :type="pwdType" v-model="form.password2" :placeholder="$t('inputPassAgain')" show-password/>
                    </el-form-item>
                </el-form>
                <template #footer>
                    <span class="dialog-footer">
                        <el-button @click="dialogVisible = false">{{ $t('cancel') }}</el-button>
                        <el-button type="primary" @click="dialogVisible = false; changePass()">{{ $t('ok') }}</el-button>
                    </span>
                </template>
            </el-dialog>
        </div>
        <el-button text circle :icon="SwitchButton" :title="$t('console.logout')" :aria-label="$t('console.logout')" @click="loginOut" />
    </div>
  </div>
</template>

<script>
import { ElMessage } from "element-plus"
import HomeSettings from './HomeSettings.vue'
import { setDark } from '@/appearance.js'
import LanguagePicker from '@/components/LanguagePicker.vue'
import { House, Lock, Document, Upload, Calendar, InfoFilled, Sunny, Moon, Grid, Monitor, User, Setting, ArrowDown, SwitchButton } from '@element-plus/icons-vue'
import { mapGetters, mapState } from 'vuex'
import Breadcrumb from '@/components/Breadcrumb'
import PublicSettings from './PublicSettings.vue'
import Hamburger from '@/components/Hamburger'
import CryptoJS from 'crypto-js'
import { apiURL } from '@/utils/endpoints.mjs'
import { sleep } from '@/utils/common'
import { homeText } from '@/utils/home-locale.mjs'
import { resetPass, logout, loginUser } from '@/api/permission'
import { version, setLoginInfo, getClashRules, setClashRules, resetClashRules } from '@/api/common'
import { getResetDay, updateResetDay } from '@/api/data'

export default {
    setup() {
        return {
            House, Lock, Document, Upload, Calendar, InfoFilled, Sunny, Moon, Setting, SwitchButton
        }
    },
    data() {
        const validatePass = (rule, value, callback) => {
            if (value.length < 5) {
                callback(new Error(this.$t('passLessError')))
            } else {
                callback()
            }
        }
        return {
            versionList: {
                version: '',
                buildDate: '',
                gitVersion: '',
                goVersion: ''
            },
            pwdType: 'password',
            dialogVisible: false,
            versionVisible: false,
            resetDayVisible: false,
            importExportVisible: false,
            loginVisible: false,
            rulesVisible: false,
            dark: document.documentElement.classList.contains('dark'),
            title: '',
            rules: '',
            resetDay: 1,
            form: {
                password1: '',
                password2: ''
            },
            registerRules: {
                password1: [
                    { required: true, trigger: 'blur', validator: validatePass }
                ],
                password2: [
                    { required: true, trigger: 'blur', validator: validatePass }
                ]
            }
        }
    },
    components: {
        LanguagePicker, HomeSettings, Grid, Monitor, User, ArrowDown,
        PublicSettings,
        Breadcrumb,
        Hamburger
    },
    created() {
        document.title = this.docTitle
    },
    computed: {
        appearanceLabel() {
            return this.$t(this.dark ? 'console.light' : 'console.dark')
        },
        ...mapState(['docTitle', 'isAdmin', 'dialogWidth']),
        ...mapGetters([
            'sidebar'
        ]),
        clashDialogWidth: () => {
            const clientWidth = document.body.clientWidth
            let clashWidth = '42%'
            if (clientWidth < 600) {
                clashWidth = '95%'
            } else if (clientWidth >= 600 && clientWidth < 1000) {
                clashWidth = '80%'
            }
            return clashWidth
        },
        uploadUrl: () => {
            return apiURL('/trojan/import')
        }
    },
    methods: {
        toggleTheme() {
            this.dark = !this.dark
            setDark(this.dark)
        },
        async handleSetLanguage(lang) {
            localStorage.setItem('language', lang)
            document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en'
            this.$i18n.locale = lang
            this.$store.dispatch('app/setLanguage', lang)
            try {
                const result = await loginUser()
                const title = homeText(result.data, lang === 'en', 'title') || this.$t('console.title')
                document.title = title
                this.$store.commit('SET_TITLE', title)
            } catch { /* 请求层显示错误。 */ }
            ElMessage({
                message: lang === 'zh' ? '切换语言成功' : 'Switch Language Success',
                type: 'success'
            })
        },
        toggleSideBar() {
            this.$store.dispatch('app/toggleSideBar')
        },
        downloadCsv() {
            const downloadUrl = apiURL('/trojan/export') + '?token=' + encodeURIComponent(this.$store.state.UserToken)
            window.open(downloadUrl)
        },
        uploadSuccess(res) {
            if (res.Msg === 'success') {
                ElMessage({
                    message: this.$t('navbar.importSuccess'),
                    type: 'success'
                })
            } else {
                ElMessage.error(res.Msg)
            }
        },
        getTitle() {
            this.title = this.$store.state.docTitle
        },
        async getResetDay() {
            const result = await getResetDay()
            this.resetDay = result.Data.resetDay
        },
        async handleResetDay() {
            const formData = new FormData()
            formData.set('day', this.resetDay)
            const result = await updateResetDay(formData)
            if (result.Msg === 'success') {
                if (this.resetDay === 0) {
                    ElMessage({
                        message: this.$t('navbar.closeResetSuccess'),
                        type: 'success'
                    })
                } else {
                    ElMessage({
                        message: this.$t('navbar.changeDaySuccess'),
                        type: 'success'
                    })
                }
            } else {
                ElMessage.error(result.Msg)
            }
            this.resetDayVisible = false
        },
        async handleLoginInfo() {
            const formData = new FormData()
            formData.set('title', this.title)
            const result = await setLoginInfo(formData)
            if (result.Msg === 'success') {
                ElMessage({
                    message: this.$t('navbar.changeTitleSuccess'),
                    type: 'success'
                })
                document.title = this.title
                this.$store.commit('SET_TITLE', this.title)
            } else {
                ElMessage.error(result.Msg)
            }
            this.loginVisible = false
        },
        async getRules() {
            const result = await getClashRules()
            this.rules = result.Data
        },
        async resetClashRules() {
            const result = await resetClashRules()
            if (result.Msg === 'success') {
                ElMessage({
                    message: this.$t('navbar.resetRulesSuccess'),
                    type: 'success'
                })
                this.rules = result.Data
            } else {
                ElMessage.error(result.Msg)
            }
        },
        async handleClashRules() {
            const formData = new FormData()
            formData.set('rules', this.rules)
            const result = await setClashRules(formData)
            if (result.Msg === 'success') {
                ElMessage({
                    message: this.$t('navbar.changeRulesSuccess'),
                    type: 'success'
                })
            } else {
                ElMessage.error(result.Msg)
            }
            this.rulesVisible = false
        },
        async systemVersion() {
            const result = await version()
            this.versionList = result.Data
        },
        async changePass() {
            const formData = new FormData()
            if (this.form.password1 !== this.form.password2) {
                ElMessage.error(this.$t('passDifferentError'))
                return
            } else {
                formData.set('password', CryptoJS.SHA224(this.form.password1).toString())
            }
            try {
                await resetPass(formData)
                ElMessage({
                    message: this.$t('navbar.resetSuccess'),
                    type: 'success'
                })
                await sleep(1000 * 2)
                await this.loginOut()
            } catch (e) {
                console.log(e)
            }
        },
        async loginOut() {
            try {
                await logout()
            } finally {
                this.$store.commit('LOGIN_OUT')
                location.replace(location.pathname)
            }
        }
    }
}
</script>
