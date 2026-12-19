<template>
  <div class="has-logo">
    <span class="sidebar-title">{{ $store.state.docTitle || $t('console.title') }}</span>
    <el-scrollbar wrap-class="scrollbar-wrapper">
      <el-menu
        :default-active="activeMenu"
        :collapse="isCollapse"
        background-color="#13161d"
        text-color="#bfcbd9"
        :unique-opened="false"
        active-text-color="#a7c3ff"
        :collapse-transition="false"
        mode="vertical"
      >
        <sidebar-item v-for="route in routes" :key="route.path" :item="route" :base-path="route.path" />
      </el-menu>
    </el-scrollbar>
  </div>
</template>

<script>
import { mapGetters } from 'vuex'
import SidebarItem from './SidebarItem'

export default {
    components: { SidebarItem },
    computed: {
        ...mapGetters([
            'sidebar'
        ]),
        routes() {
            return this.$router.options.routes.filter(route => this.$store.state.isAdmin || !['/', '/trojan'].includes(route.path))
        },
        activeMenu() {
            const route = this.$route
            const { meta, path } = route
            // if set path, the sidebar will highlight the path you set
            if (meta.activeMenu) {
                return meta.activeMenu
            }
            return ['/user', '/trojan'].includes(path) ? path + '/' : path
        },
        isCollapse() {
            return !this.sidebar.opened
        }
    }
}
</script>
