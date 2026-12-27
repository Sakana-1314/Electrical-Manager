<script setup lang="ts">
import { onBeforeUnmount, onMounted } from 'vue'
import ContextMenu from '@/components/ContextMenu.vue'
import { contextMenuState, installContextMenu } from '@/composables/useContextMenu'

/**
 * 右键菜单挂载点：在 App.vue 渲染一次，接管应用内的 `contextmenu` 事件。
 * 菜单本身 Teleport 到 body，不受布局层级与 overflow 裁剪影响。
 */
let dispose: (() => void) | null = null

onMounted(() => {
  dispose = installContextMenu()
})

onBeforeUnmount(() => {
  dispose?.()
  dispose = null
})
</script>

<template>
  <ContextMenu
    :visible="contextMenuState.visible"
    :x="contextMenuState.x"
    :y="contextMenuState.y"
    :entries="contextMenuState.entries"
  />
</template>
