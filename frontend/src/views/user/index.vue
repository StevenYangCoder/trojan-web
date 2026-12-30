<template>
  <div class="users-page">
    <header class="page-head">
      <h1>{{ $t('route.user') }}</h1>
      <el-button type="primary" :icon="Plus" @click="commonType=2;userInfo.username='';userInfo.password='';userVisible=true" v-if="isAdmin">{{ $t('console.add') }}</el-button>
    </header>
    <UsageStrip :upload="summary.up" :download="summary.down" :total="summary.total">
      <div><span><el-icon><User /></el-icon>{{ $t('console.users') }}</span><strong>{{ dataList.length }}</strong></div>
    </UsageStrip>
    <section class="surface user-directory">
      <div class="tools">
        <h2>{{ $t('console.directory') }}</h2>
        <el-input v-if="isAdmin" v-model="search" clearable :prefix-icon="Search" :placeholder="$t('user.search')" :aria-label="$t('user.search')" />
        <el-button :icon="Refresh" @click="refresh()">{{ $t('refresh') }}</el-button>
      </div>
      <div v-if="isAdmin && multipleSelection.length" class="tools selected-tools">
        <span>{{ $t('console.selected') }} {{ multipleSelection.length }}</span>
        <el-button :icon="RefreshLeft" @click="copySelection=multipleSelection;patchButton=true;commonType=1;confirmVisible=true" v-if="isAdmin">{{ $t('user.reset') }}</el-button>
        <el-button :icon="Scissor" @click="copySelection=multipleSelection;patchButton=true;quotaVisible=true" v-if="isAdmin">{{ $t('user.limitData') }}</el-button>
        <el-button type="danger" plain :icon="Delete" @click="copySelection=multipleSelection;patchButton=true;commonType=0;confirmVisible=true" v-if="isAdmin">{{ $t('delete') }}</el-button>
      </div>
    <el-table
    :data="dataList.filter(data => !search || data.Username.toLowerCase().includes(search.toLowerCase()))" max-height="max(380px, calc(100vh - 350px))" @selection-change="handleSelectionChange" class="tableShow">
        <el-table-column
        type="selection"
        width="44" v-if="isAdmin">
        </el-table-column>
        <el-table-column
        :label="$t('username')"
        prop="Username" min-width="146">
          <template #default="{ row }">
            <strong class="account"><span aria-hidden="true">{{ row.Username.slice(0,1).toUpperCase() }}</span>{{ row.Username }}</strong>
          </template>
        </el-table-column>
        <el-table-column
        :label="$t('password')"
        min-width="115">
          <template #default="{ row }">
            <div class="credential">
              <span>{{ visibleUser === row ? passwordFormatter(row) : '••••••' }}</span>
              <el-button text circle :icon="visibleUser === row ? Hide : View"
                :aria-label="$t(visibleUser === row ? 'console.hide' : 'console.reveal')"
                @click="visibleUser = visibleUser === row ? null : row" />
            </div>
          </template>
        </el-table-column>
        <el-table-column
        :label="$t('user.upload')"
        min-width="108" :sort-method="uploadSort" sortable>
          <template #default="{ row }">
            <small class="field-name">{{ $t('user.upload') }}</small>{{ uploadFormatter(row) }}
          </template>
        </el-table-column>
        <el-table-column
        :label="$t('user.download')"
        min-width="108" :sort-method="downloadSort" sortable>
          <template #default="{ row }">
            <small class="field-name">{{ $t('user.download') }}</small>{{ downloadFormatter(row) }}
          </template>
        </el-table-column>
        <el-table-column
        :label="$t('user.total')"
        min-width="105" :sort-method="totalSort" sortable>
          <template #default="{ row }">
            <small class="field-name">{{ $t('user.total') }}</small>{{ totalFormatter(row) }}
          </template>
        </el-table-column>
        <el-table-column
        :label="$t('user.quota')">
          <template #default="{ row }">
            <small class="field-name">{{ $t('user.quota') }}</small>{{ quotaFormatter(row) }}
          </template>
        </el-table-column>
        <el-table-column
        min-width="112" :label="$t('user.expiryDate')">
        <template #default="scope">
            <small class="field-name">{{ $t('user.expiryDate') }}</small>
            <div v-if="scope.row.ExpiryDate === ''">{{ $t('user.unlimit') }}</div>
            <el-popover trigger="hover" placement="top" v-else>
            <p>{{ $t('user.remaining') }}: {{ calculateDay(scope.row.ExpiryDate) }}</p>
            <template #reference>
                <div class="name-wrapper">
                    <el-tag>{{ scope.row.ExpiryDate === '' ? $t('user.unlimit') : scope.row.ExpiryDate }}</el-tag>
                </div>
            </template>
            </el-popover>
        </template>
        </el-table-column>
        <el-table-column
        width="208"
        align="center">
        <template #header>{{ $t('user.operate') }}</template>
        <template #default="scope">
            <el-button link type="primary" @click="$router.push({ name: 'traffic', query: { username: scope.row.Username } })">详情</el-button>
            <el-dropdown>
                <el-button type="primary" link>
                    {{ $t('edit') }}
                </el-button>
                <template #dropdown>
                    <el-dropdown-menu>
                        <el-dropdown-item @click="openRouting(scope.row)">{{ $t('route.routing') }}</el-dropdown-item>
                        <template v-if="isAdmin">
                            <el-dropdown-item @click="userItem=scope.row; patchButton=false; quotaVisible=true">{{ $t('user.limitData') }}</el-dropdown-item>
                            <el-dropdown-item @click="userItem=scope.row; commonType=1; patchButton=false; confirmVisible=true">{{ $t('user.reset') }}</el-dropdown-item>
                            <el-dropdown-item @click="userItem=scope.row; handelEditUser()">{{ $t('user.modifyUser') }}</el-dropdown-item>
                            <el-dropdown-item @click="userItem=scope.row; expiryShow=$t('user.setExpire'); expiryVisible=true" v-if="scope.row.ExpiryDate === ''">{{ $t('user.setExpire') }}</el-dropdown-item>
                            <div v-else>
                                <el-dropdown-item @click="userItem=scope.row; expiryShow=$t('user.editExpire'); expiryVisible=true">{{ $t('user.editExpire') }}</el-dropdown-item>
                                <el-dropdown-item @click="userItem=scope.row; cancelUserExpire()">{{ $t('user.cancelExpire') }}</el-dropdown-item>
                            </div>
                        </template>
                    </el-dropdown-menu>
                </template>
            </el-dropdown>
            <el-dropdown>
                <el-button type="primary" link>
                    {{ $t('share') }}
                </el-button>
                <template #dropdown>
                    <el-dropdown-menu>
                        <el-dropdown-item @click="userItem=scope.row;commonType=4;handleShare()">{{ $t('user.trojanShareLink') }}</el-dropdown-item>
                        <el-dropdown-item @click="userItem=scope.row;commonType=5;handleShare()">{{ $t('user.clashShareLink') }}</el-dropdown-item>
                        <el-dropdown-item @click="userItem=scope.row;handleClash()">{{ $t('user.importClash') }}</el-dropdown-item>
                    </el-dropdown-menu>
                </template>
            </el-dropdown>
            <el-button v-if="isAdmin" type="danger" link
            @click="userItem=scope.row;commonType=0;patchButton=false;confirmVisible=true"
            >{{ $t('delete') }}</el-button>
        </template>
        </el-table-column>
    </el-table>
    </section>
    <el-dialog :title="commonTitle"  v-model="userVisible" :width="dialogWidth">
        <el-input type="text" v-model="userInfo.username" :placeholder="$root.$t('user.inputUsername')" @keyup.enter="commonType === 2? handleAddUser(): handleUpdateUser()"/>
        <el-input type="text" v-model="userInfo.password" :placeholder="$root.$t('user.inputPassword')" @keyup.enter="commonType === 2? handleAddUser(): handleUpdateUser()"/>
        <template #footer>
            <el-button @click="userVisible = false">{{ $root.$t('cancel') }}</el-button>
            <el-button type="primary" @click="commonType === 2? handleAddUser(): handleUpdateUser()">{{ $root.$t('ok') }}</el-button>
        </template>
    </el-dialog>
    <el-dialog :title="commonTitle"  v-model="confirmVisible" :width="dialogWidth">
        {{ editUser }}
        <template #footer>
            <span class="dialog-footer">
                <el-button @click="confirmVisible = false;copySelection=[];">{{ $root.$t('cancel') }}</el-button>
                <el-button type="primary" @click="confirmVisible = false; patchButton ? handlePatchOpera(): handleOpera()">{{ $root.$t('ok') }}</el-button>
            </span>
        </template>
    </el-dialog>
    <el-dialog :title="quotaText" v-model="quotaVisible" :width="dialogWidth">
        {{ editUser }}
        <el-divider v-if="editUser != ''"></el-divider>
        <el-tooltip effect="dark" :content="$t('user.meanUnlimit')" placement="top">
            <el-input-number v-model="quota" :min="-1" :precision="0"></el-input-number>
        </el-tooltip>
        <el-select v-model="quotaUnit" :placeholder="$t('choice')" style="margin-left: 5px; width:80px">
            <el-option
            v-for="item in quotaOptions"
            :key="item.value"
            :label="item.value"
            :value="item.value">
            </el-option>
        </el-select>
        <template #footer>
            <span class="dialog-footer">
                <el-button @click="quotaVisible=false">{{ $root.$t('cancel') }}</el-button>
                <el-button type="primary" @click="quotaVisible=false; handleSetQuota()">{{ $root.$t('ok') }}</el-button>
            </span>
        </template>
    </el-dialog>
    <el-dialog :title="commonTitle" v-model="qrcodeVisible" :width="dialogWidth" @close="closeQRCode">
        <div id="qrcode" ref="qrcode" class="qrcodeCenter"></div>
        <p class="qrcodeCenter"> {{ shareLink }} </p>
    </el-dialog>
    <el-dialog :title="expiryShow" v-model="expiryVisible" :width="dialogWidth">
        <el-form>
            <el-form-item :label="$t('user.preset')">
                <el-select v-model="useDays" :placeholder="$t('choice')" filterable style="width: 130px;">
                    <el-option
                        v-for="item in expiryDateOptions"
                        :key="item.label"
                        :label="item.label"
                        :value="item.value">
                    </el-option>
                </el-select>
            </el-form-item>
            <el-form-item :label="$t('user.days')">
                <el-input-number v-model="useDays" :min=0></el-input-number>
            </el-form-item>
        </el-form>
        <template #footer>
            <span class="dialog-footer">
                <el-button @click="expiryVisible = false">{{ $root.$t('cancel') }}</el-button>
                <el-button type="primary" @click="expiryVisible=false; setUserExpire()">{{ $root.$t('ok') }}</el-button>
            </span>
        </template>
    </el-dialog>
  </div>
</template>

<script>
import { userList, addUser, delUser, updateUser, setExpire, cancelExpire } from '@/api/user'
import UsageStrip from '@/components/UsageStrip.vue'
import { User, View, Hide, Search, Refresh, Plus, RefreshLeft, Scissor, Delete } from '@element-plus/icons-vue'
import { setQuota, cleanData } from '@/api/data'
import { setDomain, restart } from '@/api/trojan'
import { readablizeBytes, isValidIP, base64Encode, base64Decode } from '@/utils/common'
import { mapState } from 'vuex'
import QRCode from 'easyqrcodejs'
import dayjs from 'dayjs'
import { apiURL } from '@/utils/endpoints.mjs'

export default {
    components: { User, UsageStrip },
    setup() {
        return {
            Search, View, Hide, Refresh,
            Plus,
            RefreshLeft,
            Scissor,
            Delete
        }
    },
    data() {
        return {
            search: '',
            domain: '',
            port: 0,
            shareLink: '',
            dataList: [],
            multipleSelection: [],
            copySelection: [],
            visibleUser: null,
            userVisible: false,
            confirmVisible: false,
            quotaVisible: false,
            qrcodeVisible: false,
            expiryVisible: false,
            expiryShow: '',
            patchButton: false,
            // 确认框类型: 0 删除, 1 重置流量, 2 新增用户, 3 修改用户, 4 trojan链接, 5 clash链接
            commonType: 0,
            userItem: null,
            quota: -1,
            quotaUnit: 'MB',
            useDays: 7,
            quotaOptions: [
                {
                    value: 'MB'
                },
                {
                    value: 'GB'
                }
            ],
            expiryDateOptions: [
                {
                    label: this.$t('user.week'),
                    value: 7
                },
                {
                    label: this.$t('user.month'),
                    value: 30
                },
                {
                    label: this.$t('user.season'),
                    value: 90
                },
                {
                    label: this.$t('user.halfYear'),
                    value: 183
                },
                {
                    label: this.$t('user.year'),
                    value: 365
                }
            ],
            userInfo: {
                username: '',
                password: ''
            }
        }
    },
    computed: {
        summary() {
            const up = this.dataList.reduce((sum, row) => sum + Number(row.Upload), 0)
            const down = this.dataList.reduce((sum, row) => sum + Number(row.Download), 0)
            return { up: readablizeBytes(up), down: readablizeBytes(down), total: readablizeBytes(up + down) }
        },
        ...mapState(['dialogWidth', 'isAdmin']),
        commonTitle: function() {
            let text = ''
            if (this.commonType === 4) {
                text = this.$t('user.trojanShareLink')
            } else if (this.commonType === 5) {
                text = this.$t('user.clashShareLink')
            } else if (this.commonType === 2) {
                text = this.$t('user.addUser')
            } else if (this.commonType === 3) {
                text = this.$t('user.modifyUser2') + this.userItem.Username + this.$t('user.userpass')
            } else if (this.commonType === 0) {
                if (this.patchButton) {
                    text = this.$t('user.patchDelUser')
                } else if (this.userItem !== null) {
                    text = this.$t('user.delUser') + this.userItem.Username + ' ?'
                }
            } else if (this.commonType === 1) {
                if (this.patchButton) {
                    text = this.$t('user.patchReset')
                } else if (this.userItem !== null) {
                    text = this.$t('user.resetUser') + this.userItem.Username + this.$t('user.data')
                }
            }
            return text
        },
        editUser: function() {
            if (this.patchButton) {
                let result = ''
                for (let i = 0; i < this.copySelection.length; i++) {
                    result += ', ' + this.copySelection[i].Username
                }
                return result.substring(1)
            } else {
                return ''
            }
        },
        quotaText: function() {
            if (this.patchButton) {
                return `${this.$t('user.patchLimitUser')}`
            } else {
                if (this.userItem !== null) {
                    return `${this.$t('user.limitUser')} ${this.userItem.Username} ${this.$t('user.data')}`
                } else {
                    return ''
                }
            }
        }
    },
    created() {
        this.refresh()
    },
    methods: {
        openRouting(user) {
            this.$router.push({ name: 'routing', query: { username: user.Username } })
        },
        handleSelectionChange(val) {
            this.multipleSelection = val
        },
        passwordFormatter(row) {
            return base64Decode(row.Password)
        },
        quotaFormatter(row) {
            return row.Quota === -1 ? this.$t('user.unlimit') : readablizeBytes(row.Quota)
        },
        expiryFormatter(row) {
            return row.ExpiryDate === '' ? this.$t('user.unlimit') : row.ExpiryDate
        },
        uploadFormatter(row) {
            return readablizeBytes(row.Upload)
        },
        downloadFormatter(row) {
            return readablizeBytes(row.Download)
        },
        totalFormatter(row) {
            return readablizeBytes(row.Download + row.Upload)
        },
        uploadSort(a, b) {
            return a.Upload - b.Upload
        },
        downloadSort(a, b) {
            return a.Download - b.Download
        },
        totalSort(a, b) {
            return (a.Download + a.Upload) - (b.Download + b.Upload)
        },
        handleShare() {
            if (this.commonType === 4) {
                let remark = encodeURIComponent(`${this.domain}:${this.port}`)
                this.shareLink = `trojan://${base64Decode(this.userItem.Password)}@${this.domain}:${this.port}#${remark}`
            } else if (this.commonType === 5) {
                let userInfo = base64Encode(`{"user": "${this.userItem.Username}", "pass": "${base64Decode(this.userItem.Password)}"}`)
                this.shareLink = apiURL('/trojan/user/subscribe') + '?token=' + encodeURIComponent(userInfo)
            }
            this.$nextTick(() => {
                // eslint-disable-next-line
                new QRCode(this.$refs.qrcode, {
                    width: 200,
                    height: 200,
                    text: this.shareLink
                })
            })
            this.qrcodeVisible = true
        },
        handleClash() {
            let userInfo = base64Encode(`{"user": "${this.userItem.Username}", "pass": "${base64Decode(this.userItem.Password)}"}`)
            let url = apiURL('/trojan/user/subscribe') + '?token=' + encodeURIComponent(userInfo)
            window.location.href = `clash://install-config?url=${url}`
        },
        handelEditUser() {
            this.userInfo.username = this.userItem.Username
            this.userInfo.password = base64Decode(this.userItem.Password)
            this.commonType = 3
            this.userVisible = true
        },
        closeQRCode() {
            this.$refs.qrcode.innerHTML = ''
        },
        calculateDay(day) {
            return dayjs(day).diff(dayjs(dayjs().format('YYYY-MM-DD')), 'day')
        },
        async setUserExpire() {
            const formData = new FormData()
            formData.set('id', this.userItem.ID)
            formData.set('useDays', this.useDays)
            const result = await setExpire(formData)
            if (result.Msg === 'success') {
                this.$message({
                    message: `${this.$t('user.setExpireSuccess')}`,
                    type: 'success'
                })
            } else {
                this.$message.error(result.Msg)
            }
            this.userItem = null
            this.refresh()
        },
        async cancelUserExpire() {
            const result = await cancelExpire(this.userItem.ID)
            if (result.Msg === 'success') {
                this.$message({
                    message: `${this.$t('user.cancelExpireSuccess')}`,
                    type: 'success'
                })
            } else {
                this.$message.error(result.Msg)
            }
            this.userItem = null
            this.refresh()
        },
        async requestQuota() {
            const formData = new FormData()
            formData.set('id', this.userItem.ID)
            formData.set('quota', this.quota)
            const result = await setQuota(formData)
            if (result.Msg === 'success') {
                this.$message({
                    message: `${this.$t('user.limitUser2')} ${this.userItem.Username} ${this.$t('user.limitSuccess')}`,
                    type: 'success'
                })
            } else {
                this.$message.error(result.Msg)
            }
        },
        async handleSetQuota() {
            if (this.quota !== -1) {
                if (this.quotaUnit === 'MB') {
                    this.quota = this.quota * 1024 * 1024
                } else if (this.quotaUnit === 'GB') {
                    this.quota = this.quota * 1024 * 1024 * 1024
                }
            }
            if (this.patchButton) {
                for (let i = 0; i < this.copySelection.length; i++) {
                    this.userItem = this.copySelection[i]
                    await this.requestQuota()
                }
            } else {
                await this.requestQuota()
            }
            this.userItem = null
            this.quota = 0
            this.refresh()
        },
        async handlePatchOpera() {
            let successText = ''
            let result = null
            if (this.commonType === 0) {
                this.$store.commit('SET_NOERROR', true)
            }
            for (let i = 0; i < this.copySelection.length; i++) {
                this.userItem = this.copySelection[i]
                if (this.commonType === 0) {
                    try {
                        result = await delUser(this.userItem.ID)
                    } catch {
                        result = { Msg: 'success' }
                    }
                    successText = `${this.$t('user.delUser1')}${this.userItem.Username}${this.$t('user.success')}`
                } else if (this.commonType === 1) {
                    result = await cleanData(this.userItem.ID)
                    successText = `${this.$t('user.resetUser1')}${this.userItem.Username}${this.$t('user.success')}`
                }
                if (result.Msg === 'success') {
                    this.$message({
                        message: successText,
                        type: 'success'
                    })
                    this.userItem = null
                } else {
                    this.$message.error(result.Msg)
                }
            }
            if (this.commonType === 0) {
                this.$store.commit('SET_NOERROR', false)
            }
            this.refresh()
        },
        async handleOpera() {
            let successText = ''
            let result = null
            if (this.commonType === 0) {
                this.$store.commit('SET_NOERROR', true)
                try {
                    result = await delUser(this.userItem.ID)
                } catch {
                    result = { Msg: 'success' }
                }
                this.$store.commit('SET_NOERROR', false)
                successText = `${this.$t('user.delUser1')}${this.userItem.Username}${this.$t('user.success')}`
            } else if (this.commonType === 1) {
                result = await cleanData(this.userItem.ID)
                successText = `${this.$t('user.resetUser1')}${this.userItem.Username}${this.$t('user.success')}`
            }
            if (result.Msg === 'success') {
                this.$message({
                    message: successText,
                    type: 'success'
                })
            } else {
                this.$message.error(result.Msg)
            }
            this.refresh()
        },
        async handleUpdateUser() {
            if (this.userInfo.username === '' || this.userInfo.password === '') {
                this.$message.error(this.$t('inputNotNull'))
                return
            }
            if (this.userInfo.username === 'admin') {
                this.$message.error(this.$t('user.limitAdmin'))
                return
            }
            const formData = new FormData()
            formData.set('id', this.userItem.ID)
            formData.set('username', this.userInfo.username)
            try {
                formData.set('password', base64Encode(this.userInfo.password))
            } catch (e) {
                this.$message.error(this.$t('user.passLimit'))
                return
            }
            const result = await updateUser(formData)
            this.userVisible = false
            this.refresh()
            if (result.Msg === 'success') {
                this.$message({
                    message: `${this.$t('user.modifyUser2')}${this.userInfo.username}${this.$t('user.success')}`,
                    type: 'success'
                })
                this.$store.commit('SET_NOERROR', true)
                try {
                    await restart().catch()
                } catch(e) {
                    this.$store.commit('SET_NOERROR', false)
                }
            } else {
                this.$message.error(result.Msg)
            }
        },
        async handleAddUser() {
            if (this.userInfo.username === '' || this.userInfo.password === '') {
                this.$message.error(this.$t('inputNotNull'))
                return
            }
            if (this.userInfo.username === 'admin') {
                this.$message.error(this.$t('user.limitAdmin'))
                return
            }
            const formData = new FormData()
            formData.set('username', this.userInfo.username)
            try {
                formData.set('password', base64Encode(this.userInfo.password))
            } catch (e) {
                this.$message.error(this.$t('user.passLimit'))
                return
            }
            const result = await addUser(formData)
            if (result.Msg === 'success') {
                this.$message({
                    message: `${this.$t('user.addUser2')}${this.userInfo.username}${this.$t('user.success')}`,
                    type: 'success'
                })
                this.userInfo.username = ''
                this.userInfo.password = ''
            } else {
                this.$message.error(result.Msg)
            }
            this.userVisible = false
            this.refresh()
        },
        refresh() {
            this.visibleUser = null
            this.dataList = []
            this.domain = ''
            this.getUserList()
        },
        async getUserList() {
            const result = await userList()
            if (result.Msg === 'success') {
                if (result.Data.userList === null) {
                    this.dataList = []
                } else {
                    this.dataList = result.Data.userList
                }
                this.port = result.Data.port
                if (result.Data.domain !== '') {
                    this.domain = result.Data.domain
                } else {
                    const hostname = window.location.hostname
                    if (!isValidIP(hostname)) {
                        this.domain = hostname
                        const formData = new FormData()
                        formData.set('domain', this.domain)
                        this.$store.commit('SET_NPROGRESS', false)
                        this.$store.commit('SET_NOERROR', true)
                        try {
                            await setDomain(formData)
                        } catch (e) {
                            this.$store.commit('SET_NPROGRESS', true)
                            this.$store.commit('SET_NOERROR', false)
                        }
                    }
                }
            } else {
                this.$message.error(result.Msg)
            }
        }
    }
}
</script>

<style lang="scss">
.qrcodeCenter {
    margin: 0 auto;
    width: 200px;
    overflow-wrap: anywhere;
}
</style>
