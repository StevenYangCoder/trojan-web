<template>
  <section class="app-main">
    <Breadcrumb v-if="$route.meta.activeMenu && $store.state.app.device !== 'mobile'" class="nested-path" />
      <router-view v-slot="{ Component }">
      <transition appear name="fade-transform" mode="out-in">
          <component :is="Component" :key="key" />
      </transition>
    </router-view>
  </section>
</template>

<script>
import Breadcrumb from '@/components/Breadcrumb'
export default {
    components: { Breadcrumb },
    name: 'AppMain',
    computed: {
        key() {
            return this.$route.path
        }
    }
}
</script>

<style lang="scss" scoped>
.app-main {
    position: relative;
    box-sizing: border-box;
    overflow: hidden;
    padding: 100px clamp(16px, 3.6vw, 58px) 40px;
    max-width: 1500px;
    margin: auto;
}
</style>
