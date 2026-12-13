import { ref } from 'vue'
import { readTableMode, writeTableMode, type TableMode } from '@/utils/tableMode'

/**
 * 全局表格模式（表格模式 / 紧凑列表 / 舒适列表）。
 *
 * 单一模块级 ref：所有 DataTable 共用同一个偏好，用户菜单切换后立即生效，
 * 不落库、不产生请求；取值只记在浏览器本地，与主题一样属于本机外观偏好。
 */
const mode = ref<TableMode>(readTableMode())

export function useTableMode() {
  function setMode(value: TableMode) {
    mode.value = writeTableMode(value)
  }
  return { mode, setMode }
}
