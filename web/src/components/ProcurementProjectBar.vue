<script setup lang="ts">
import { computed } from 'vue'
import { useProjectStore } from '@/stores/project'

/** 申购管理模块内部的项目切换条：切换后整页刷新，其他模块不展示项目切换。 */
const project = useProjectStore()

const options = computed(() =>
  project.enabledProjects.map((item) => ({
    label: item.name?.trim() || '未命名项目',
    value: item.id,
  })),
)

function onUpdate(value: number | null) {
  if (value !== null) project.select(value)
}
</script>

<template>
  <div class="procurement-project-bar">
    <span class="procurement-project-label">申购项目</span>
    <n-select
      class="procurement-project-select"
      size="small"
      :value="project.currentProjectId"
      :options="options"
      :disabled="options.length <= 1"
      placeholder="暂无可用项目"
      @update:value="onUpdate"
    />
    <span class="procurement-project-hint"> 切换后整页刷新，影响申购数据与智能体的申购工具 </span>
  </div>
</template>

<style scoped>
.procurement-project-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
  padding: 8px 12px;
  border: 1px solid var(--color-border-subtle);
  border-radius: 10px;
  background: var(--color-bg);
}
.procurement-project-label {
  flex: none;
  color: var(--color-text-strong);
  font-size: 13px;
  font-weight: 600;
}
.procurement-project-select {
  width: 220px;
  max-width: 50vw;
}
.procurement-project-hint {
  min-width: 0;
  overflow: hidden;
  color: var(--color-text-muted);
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
@media (max-width: 768px) {
  .procurement-project-hint {
    display: none;
  }
  .procurement-project-select {
    flex: 1;
    width: auto;
    max-width: none;
  }
}
</style>
