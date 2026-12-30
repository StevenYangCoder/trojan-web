<template><div ref="host" /></template>
<script setup>
import { ref, watch, onMounted, onBeforeUnmount } from 'vue'
import { mountLanguagePicker } from '@/utils/language-picker'
const props=defineProps({language:String})
const emit=defineEmits(['change'])
const host=ref()
let cleanup=()=>{}
function render() {
    if (!host.value) return
    cleanup()
    cleanup=mountLanguagePicker(host.value,props.language,lang=>emit('change',lang))
}
onMounted(render)
watch(()=>props.language,render)
onBeforeUnmount(()=>cleanup())
</script>
