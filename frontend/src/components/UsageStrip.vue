<template>
  <div class="usage-strip">
    <slot />
    <div><span><el-icon class="up"><Top /></el-icon>{{ $t('user.upload') }}</span><strong>{{ upload }}</strong></div>
    <div><span><el-icon class="down"><Bottom /></el-icon>{{ $t('user.download') }}</span><strong>{{ download }}</strong></div>
    <div><span><el-icon><DataAnalysis /></el-icon>{{ $t('user.total') }}</span><strong>{{ total }}</strong></div>
  </div>
</template>
<script setup>
import { Top, Bottom, DataAnalysis } from '@element-plus/icons-vue'
defineProps(['upload', 'download', 'total'])
</script>
