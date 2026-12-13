<script setup lang="ts">
/**
 * 检修作业 · 报修页入口：按视口切换两套形态。
 *
 * - 手机（≤768px，与全局移动端断点一致）：问卷式报修表单 + 我的报修记录；
 * - 桌面：筛选 / 分页列表 + 报修弹窗，保持管理列表的统一排版。
 */
import { useMediaQuery } from '@vueuse/core'
import RepairDesktopReport from './RepairDesktopReport.vue'
import RepairMobileReport from './RepairMobileReport.vue'

const isMobile = useMediaQuery('(max-width: 768px)')
</script>

<template>
  <RepairMobileReport v-if="isMobile" />
  <RepairDesktopReport v-else />
</template>
