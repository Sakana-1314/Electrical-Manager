// @vitest-environment node
/**
 * 台账浏览页首次加载态的接线守卫。
 *
 * 目录尚未返回时右栏也要保持表格骨架与面包屑 / 筛选占位，避免整页塌陷成空白 + 空态图标；
 * 表格常驻（不再按 model 条件卸载）才能命中 `:has(.data-table)` 的全高布局规则。
 * 移动端表格卡片加载中用骨架卡片占位，并把页面的空态 / 报错插槽透传下来。
 */
import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const web = process.cwd()
const browse = readFileSync(`${web}/src/views/ledger/LedgerBrowseView.vue`, 'utf8')
const persistent = readFileSync(`${web}/src/components/PersistentDataTable.vue`, 'utf8')
const mobileCards = readFileSync(`${web}/src/components/MobileTableCards.vue`, 'utf8')

describe('台账浏览加载态', () => {
  it('目录未返回时左右两栏都有骨架占位，表格不因缺数据被卸载', () => {
    // 表格常驻：加载 / 报错时页面仍有 .data-table，全高布局不会先塌陷再跳回
    expect(browse).not.toMatch(/<DataTable\s+v-if="model"/)
    expect(browse).toContain(
      'const tableLoading = computed(() => (model.value ? levelLoading.value : treeLoading.value))',
    )
    expect(browse).toContain(':loading="tableLoading"')
    expect(browse).toContain('class="ledger-tree-skeleton"')
    expect(browse).toContain('aria-label="正在加载台账目录"')
    expect(browse).toContain('class="ledger-browse-bar__loading"')
    // 首次加载还没有可翻页的数据，不显示「共 0 条」分页条
    expect(browse).toContain(':pagination="tablePagination"')
    // 不再把加载态做成空态占位卡片
    expect(browse).not.toContain('ledger-level-fallback')
    expect(browse).not.toContain('正在加载台账目录…')
  })

  it('移动端表格卡片加载中显示骨架卡片并透传空态插槽', () => {
    expect(persistent).toContain(':loading="loading"')
    expect(persistent).toContain('<template #empty><slot name="empty" /></template>')
    expect(mobileCards).toContain('v-if="loading && !cards.length"')
    expect(mobileCards).toContain('mobile-card-skeleton')
    expect(mobileCards).toContain('<slot v-if="!cards.length" name="empty">')
  })
})
