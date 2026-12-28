import { onActivated, onBeforeUnmount, onDeactivated, onMounted, type Ref } from 'vue'
import { ReorderThreeOutline } from '@vicons/ionicons5'
import { registerContextMenuProvider, type ContextMenuEntry } from '@/composables/useContextMenu'

/**
 * 把列表页的「调整顺序」接入应用内右键菜单。
 *
 * - 只在列表行（桌面表格单元格 / 移动端记录卡）上出现，条件与页面主按钮一致（可写 + 可调整）。
 * - 命令排在内置复制命令之前，并用分隔线与复制命令分组；动作复用页面的「调整顺序」入口。
 * - keep-alive 页面停用时注销 provider，避免后台实例继续参与菜单构造。
 */
export interface UseReorderContextMenuOptions {
  /** 当前是否显示命令（写权限 + 列表可调整） */
  canShow: () => boolean
  /** 打开调整顺序弹窗（与主按钮共用） */
  open: () => void
  /** 列表区域容器：右键落点必须位于其中 */
  tableArea: Ref<HTMLElement | null>
}

export function useReorderContextMenu(options: UseReorderContextMenuOptions): void {
  let dispose: (() => void) | null = null

  function provider(target: HTMLElement): ContextMenuEntry[] | null {
    if (!options.canShow()) return null
    const area = options.tableArea.value
    if (!area || !area.contains(target)) return null
    if (!target.closest('.n-data-table-td, .mobile-card')) return null
    return [
      {
        key: 'reorder',
        label: '调整顺序',
        icon: ReorderThreeOutline,
        action: options.open,
      },
      { type: 'separator', key: 'separator-reorder' },
    ]
  }

  function install() {
    if (dispose) return
    dispose = registerContextMenuProvider(provider)
  }

  function uninstall() {
    dispose?.()
    dispose = null
  }

  onMounted(install)
  onActivated(install)
  onDeactivated(uninstall)
  onBeforeUnmount(uninstall)
}
