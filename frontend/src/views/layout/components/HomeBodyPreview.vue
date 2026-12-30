<template><div ref="host" class="body-preview" /></template>
<script setup>
import { ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { mountHomeBody } from '@/utils/home-html.mjs'
const props=defineProps({source:String,title:String})
const host=ref()
let stop=()=>{}
function render() { if(host.value) {stop();stop=mountHomeBody(host.value,props.source,props.title)} }
onMounted(render)
watch(()=>[props.source,props.title],render)
onBeforeUnmount(()=>stop())
</script>
<style scoped>
.body-preview { border:1px solid var(--line); border-radius:8px; padding:16px; }
.body-preview:deep(.home-plain) { white-space:pre-wrap;overflow-wrap:anywhere; }
</style>
