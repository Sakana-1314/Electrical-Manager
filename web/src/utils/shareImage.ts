import type { ShareType } from '@/api/generated'
import { formatDate } from '@/utils/time'

/**
 * 分享图片渲染：在浏览器 / 小程序 web-view 内用 Canvas 2D 生成 PNG。
 *
 * - 只渲染分享配置的列，并始终排除「图片」列；
 * - 表格按内容自动换行，超出画布安全尺寸时按行拆成多页（每页重复标题、表头与小程序码）；
 * - 小程序码由调用方以图片资源传入，避免跨域画布污染。
 */

export type ShareImageRow = Record<string, unknown>

export interface ShareImageColumn {
  key: string
  label: string
  width: number
  align: 'left' | 'right'
}

type ValueKind = 'text' | 'date' | 'quantity'

interface ColumnDef extends ShareImageColumn {
  kind: ValueKind
}

const PLAN_COLUMN_DEFS: ColumnDef[] = [
  { key: 'plan_date', label: '需求日期', width: 110, align: 'left', kind: 'date' },
  { key: 'material_code', label: '物料编码', width: 130, align: 'left', kind: 'text' },
  { key: 'category', label: '类别', width: 100, align: 'left', kind: 'text' },
  { key: 'urgency', label: '紧急程度', width: 90, align: 'left', kind: 'text' },
  { key: 'demand_department', label: '需求部门', width: 150, align: 'left', kind: 'text' },
  { key: 'name', label: '名称', width: 170, align: 'left', kind: 'text' },
  { key: 'model_spec', label: '型号规格', width: 190, align: 'left', kind: 'text' },
  { key: 'planned_qty', label: '数量', width: 110, align: 'right', kind: 'quantity' },
  { key: 'actual_demand_person', label: '提报员工', width: 120, align: 'left', kind: 'text' },
  { key: 'purchase_responsible', label: '实际需求人', width: 120, align: 'left', kind: 'text' },
  { key: 'subitem_no', label: '子项号', width: 90, align: 'left', kind: 'text' },
  { key: 'usage', label: '用途', width: 210, align: 'left', kind: 'text' },
  { key: 'status', label: '状态', width: 100, align: 'left', kind: 'text' },
]

const RECORD_COLUMN_DEFS: ColumnDef[] = [
  { key: 'plan_date', label: '需求日期', width: 110, align: 'left', kind: 'date' },
  { key: 'purchase_order_no', label: '申购单号', width: 140, align: 'left', kind: 'text' },
  { key: 'trace_no', label: '追溯号', width: 130, align: 'left', kind: 'text' },
  { key: 'category', label: '类别', width: 100, align: 'left', kind: 'text' },
  { key: 'demand_department', label: '需求部门', width: 150, align: 'left', kind: 'text' },
  { key: 'material_name', label: '物资名称', width: 180, align: 'left', kind: 'text' },
  { key: 'model_spec', label: '型号规格', width: 190, align: 'left', kind: 'text' },
  { key: 'purchase_qty', label: '申购数量', width: 110, align: 'right', kind: 'quantity' },
  { key: 'actual_demand_person', label: '提报员工', width: 120, align: 'left', kind: 'text' },
  { key: 'purchase_responsible', label: '实际需求人', width: 120, align: 'left', kind: 'text' },
  { key: 'salesperson', label: '业务员', width: 100, align: 'left', kind: 'text' },
  { key: 'subitem_no', label: '子项号', width: 90, align: 'left', kind: 'text' },
  { key: 'usage', label: '用途', width: 210, align: 'left', kind: 'text' },
  { key: 'status', label: '状态', width: 100, align: 'left', kind: 'text' },
]

const LEDGER_COLUMN_DEFS: ColumnDef[] = [
  { key: 'subitem_no', label: '子项号', width: 90, align: 'left', kind: 'text' },
  { key: 'name', label: '名称', width: 160, align: 'left', kind: 'text' },
  { key: 'model_spec', label: '型号', width: 180, align: 'left', kind: 'text' },
  { key: 'parent', label: '所属台账', width: 170, align: 'left', kind: 'text' },
  { key: 'quantity', label: '数量', width: 100, align: 'right', kind: 'quantity' },
  { key: 'usage', label: '用途', width: 200, align: 'left', kind: 'text' },
  { key: 'maker', label: '制作人', width: 110, align: 'left', kind: 'text' },
  { key: 'reviewer', label: '审核人', width: 110, align: 'left', kind: 'text' },
  { key: 'remark', label: '备注', width: 220, align: 'left', kind: 'text' },
  { key: 'tags', label: '标签', width: 200, align: 'left', kind: 'text' },
]

/** 图片列始终不进入分享图（即使分享页选择了它）。 */
export const SHARE_IMAGE_EXCLUDED_KEYS: readonly string[] = ['images']

function columnDefsFor(shareType: ShareType): ColumnDef[] {
  if (shareType === 'purchase_record') return RECORD_COLUMN_DEFS
  if (shareType === 'ledger_item') return LEDGER_COLUMN_DEFS
  return PLAN_COLUMN_DEFS
}

/** 解析分享图实际渲染的列：按注册表顺序过滤，跳过「图片」列。 */
export function resolveShareImageColumns(
  shareType: ShareType,
  configuredColumns: string[] | null | undefined,
): ShareImageColumn[] {
  const defs = columnDefsFor(shareType).filter(
    (def) => !SHARE_IMAGE_EXCLUDED_KEYS.includes(def.key),
  )
  const keys = configuredColumns && configuredColumns.length > 0 ? configuredColumns : null
  const selected = keys
    ? defs.filter((def) => keys.includes(def.key))
    : defs.filter((def) => def.key !== 'status')
  return selected.map(({ key, label, width, align }) => ({ key, label, width, align }))
}

function formatCellValue(kind: ValueKind, value: unknown, unit: unknown): string {
  if (kind === 'quantity') {
    if (value == null || value === '') return '—'
    return `${String(value)}${unit == null ? '' : String(unit)}`
  }
  if (value == null || value === '') return kind === 'date' ? '—' : ''
  if (kind === 'date') return formatDate(String(value))
  return String(value)
}

export function shareImageCellText(
  row: ShareImageRow,
  column: ShareImageColumn,
  shareType: ShareType,
): string {
  const def = columnDefsFor(shareType).find((item) => item.key === column.key)
  if (!def) return ''
  if (def.key === 'planned_qty') return formatCellValue('quantity', row.planned_qty, row.unit_name)
  if (def.key === 'purchase_qty')
    return formatCellValue('quantity', row.purchase_qty, row.unit_name)
  if (def.key === 'quantity') return formatCellValue('quantity', row.quantity, row.unit_name)
  if (def.key === 'tags') {
    const tags = row.tags
    return Array.isArray(tags) ? tags.map((tag) => String(tag)).join('、') : ''
  }
  return formatCellValue(def.kind, row[def.key], row.unit_name)
}

export interface RenderShareImageOptions {
  shareType: ShareType
  columns: ShareImageColumn[]
  rows: ShareImageRow[]
  title: string
  titleSuffix?: string
  metaLines: string[]
  qrImage: CanvasImageSource
}

interface PreparedRow {
  cells: string[][]
  height: number
}

const SCALE = 2
const PADDING = 32
const CELL_PAD_X = 10
const CELL_PAD_Y = 8
const CELL_LINE_HEIGHT = 20
const MIN_ROW_HEIGHT = 36
const TABLE_HEADER_HEIGHT = 44
const QR_SIZE = 96
const HEADER_GAP = 18
const SAFE_PIXEL_COUNT = 15_000_000
const MAX_LOGICAL_HEIGHT = 3000
const TITLE_FONT = '700 26px "PingFang SC", "Microsoft YaHei", sans-serif'
const META_FONT = '14px "PingFang SC", "Microsoft YaHei", sans-serif'
const CELL_FONT = '14px "PingFang SC", "Microsoft YaHei", sans-serif'
const HEADER_FONT = '600 14px "PingFang SC", "Microsoft YaHei", sans-serif'
const TITLE_SUFFIX_FONT = '400 13px "PingFang SC", "Microsoft YaHei", sans-serif'

function wrapText(
  ctx: CanvasRenderingContext2D,
  raw: string,
  maxWidth: number,
  font: string,
): string[] {
  ctx.font = font
  const text = String(raw ?? '')
  const paragraphs = text.split(/\r?\n/)
  const lines: string[] = []
  for (const paragraph of paragraphs) {
    if (paragraph === '') {
      lines.push('')
      continue
    }
    let current = ''
    for (const ch of Array.from(paragraph)) {
      const candidate = current + ch
      if (current && ctx.measureText(candidate).width > maxWidth) {
        lines.push(current)
        current = ch
      } else {
        current = candidate
      }
    }
    lines.push(current)
  }
  return lines.length > 0 ? lines : ['']
}

function measureAndWrap(
  ctx: CanvasRenderingContext2D,
  columns: ShareImageColumn[],
  widths: number[],
  rows: ShareImageRow[],
  shareType: ShareType,
): PreparedRow[] {
  return rows.map((row) => {
    const cells = columns.map((column, index) => {
      const text = shareImageCellText(row, column, shareType)
      return wrapText(ctx, text, widths[index] - CELL_PAD_X * 2, CELL_FONT)
    })
    const maxLines = cells.reduce((max, lines) => Math.max(max, lines.length), 1)
    return {
      cells,
      height: Math.max(MIN_ROW_HEIGHT, maxLines * CELL_LINE_HEIGHT + CELL_PAD_Y * 2),
    }
  })
}

function drawCellLines(
  ctx: CanvasRenderingContext2D,
  lines: string[],
  x: number,
  y: number,
  width: number,
  rowHeight: number,
  align: 'left' | 'right',
) {
  ctx.font = CELL_FONT
  ctx.fillStyle = '#1c1c1e'
  const lineHeight = CELL_LINE_HEIGHT
  const totalHeight = lines.length * lineHeight
  let textY = y + Math.max(CELL_PAD_Y, (rowHeight - totalHeight) / 2 + CELL_LINE_HEIGHT * 0.78)
  for (const line of lines) {
    const textWidth = ctx.measureText(line).width
    const textX = align === 'right' ? x + width - CELL_PAD_X - textWidth : x + CELL_PAD_X
    ctx.fillText(line, textX, textY)
    textY += lineHeight
  }
}

function canvasToBlob(canvas: HTMLCanvasElement): Promise<Blob> {
  return new Promise((resolve, reject) => {
    canvas.toBlob((blob) => {
      if (blob) resolve(blob)
      else reject(new Error('生成图片失败'))
    }, 'image/png')
  })
}

/** 渲染分享图片，返回按页拆分的 PNG Blob 列表（通常只有一张）。 */
export async function renderShareImages(options: RenderShareImageOptions): Promise<Blob[]> {
  const { shareType, columns, rows, title, titleSuffix, metaLines, qrImage } = options
  if (columns.length === 0) {
    throw new Error('请至少选择一列非图片列')
  }
  const measureCanvas = document.createElement('canvas')
  const measureCtx = measureCanvas.getContext('2d')
  if (!measureCtx) throw new Error('当前环境不支持生成图片')

  const widths = columns.map((column) => Math.max(60, column.width))
  const tableWidth = widths.reduce((sum, width) => sum + width, 0)
  const logicalWidth = Math.max(820, tableWidth + PADDING * 2)
  const extraWidth = logicalWidth - PADDING * 2 - tableWidth
  if (extraWidth > 0) {
    const ratio = extraWidth / tableWidth
    for (let i = 0; i < widths.length; i++) widths[i] += widths[i] * ratio
  }

  const preparedRows = measureAndWrap(measureCtx, columns, widths, rows, shareType)
  const contentWidth = logicalWidth - PADDING * 2
  const headerLeftWidth = Math.max(240, contentWidth - QR_SIZE - 24)
  const suffix = String(titleSuffix ?? '').trim()
  measureCtx.font = TITLE_SUFFIX_FONT
  const suffixWidth = suffix ? measureCtx.measureText(suffix).width : 0
  const titleLines = wrapText(
    measureCtx,
    title,
    Math.max(80, headerLeftWidth - suffixWidth - (suffix ? 8 : 0)),
    TITLE_FONT,
  )
  const metaWrapped = metaLines.flatMap((line) =>
    wrapText(measureCtx, line, headerLeftWidth, META_FONT),
  )
  const headerTextHeight =
    titleLines.length * 36 + (metaWrapped.length > 0 ? 10 + metaWrapped.length * 20 : 0)
  const headerHeight = Math.max(headerTextHeight, QR_SIZE)
  const headerBlockHeight = PADDING + headerHeight + HEADER_GAP

  const maxLogicalHeight = Math.min(
    MAX_LOGICAL_HEIGHT,
    Math.max(1200, Math.floor(SAFE_PIXEL_COUNT / (SCALE * SCALE * logicalWidth))),
  )
  const fixedHeight = headerBlockHeight + TABLE_HEADER_HEIGHT + PADDING + 28
  const rowBudget = Math.max(80, maxLogicalHeight - fixedHeight)

  const pages: PreparedRow[][] = []
  if (preparedRows.length === 0) {
    pages.push([])
  } else {
    let current: PreparedRow[] = []
    let used = 0
    for (const row of preparedRows) {
      if (current.length > 0 && used + row.height > rowBudget) {
        pages.push(current)
        current = []
        used = 0
      }
      current.push(row)
      used += row.height
    }
    if (current.length > 0) pages.push(current)
  }

  const blobs: Blob[] = []
  for (let pageIndex = 0; pageIndex < pages.length; pageIndex++) {
    const pageRows = pages[pageIndex]
    const tableBodyHeight = pageRows.reduce((sum, row) => sum + row.height, 0)
    const emptyHeight = pageRows.length === 0 ? MIN_ROW_HEIGHT : 0
    const pageIndexHeight = pages.length > 1 ? 28 : 0
    const logicalHeight = Math.ceil(
      headerBlockHeight +
        TABLE_HEADER_HEIGHT +
        tableBodyHeight +
        emptyHeight +
        pageIndexHeight +
        PADDING,
    )
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(logicalWidth * SCALE)
    canvas.height = Math.round(logicalHeight * SCALE)
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('当前环境不支持生成图片')
    ctx.scale(SCALE, SCALE)
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, logicalWidth, logicalHeight)

    let cursorY = PADDING
    ctx.fillStyle = '#1c1c1e'
    ctx.font = TITLE_FONT
    ctx.textBaseline = 'alphabetic'
    let lastTitleLine = ''
    let lastTitleBaseline = cursorY + 26
    for (const line of titleLines) {
      lastTitleLine = line
      lastTitleBaseline = cursorY + 26
      ctx.fillText(line, PADDING, lastTitleBaseline)
      cursorY += 36
    }
    if (suffix) {
      ctx.font = TITLE_FONT
      const lastTitleWidth = ctx.measureText(lastTitleLine).width
      ctx.font = TITLE_SUFFIX_FONT
      ctx.fillStyle = '#6e6e73'
      ctx.fillText(suffix, PADDING + lastTitleWidth + 5, lastTitleBaseline)
      ctx.font = TITLE_FONT
    }
    if (metaWrapped.length > 0) {
      cursorY += 10
      ctx.font = META_FONT
      ctx.fillStyle = '#6e6e73'
      for (const line of metaWrapped) {
        ctx.fillText(line, PADDING, cursorY + 15)
        cursorY += 20
      }
    }
    ctx.drawImage(qrImage, logicalWidth - PADDING - QR_SIZE, PADDING, QR_SIZE, QR_SIZE)

    const tableStartX = PADDING
    const tableStartY = headerBlockHeight
    ctx.fillStyle = '#f2f2f7'
    ctx.fillRect(tableStartX, tableStartY, contentWidth, TABLE_HEADER_HEIGHT)
    ctx.strokeStyle = '#d1d1d6'
    ctx.lineWidth = 1
    ctx.strokeRect(tableStartX + 0.5, tableStartY + 0.5, contentWidth - 1, TABLE_HEADER_HEIGHT - 1)
    let headerX = tableStartX
    ctx.font = HEADER_FONT
    ctx.fillStyle = '#1c1c1e'
    columns.forEach((column, index) => {
      const w = widths[index]
      if (index > 0) {
        ctx.beginPath()
        ctx.moveTo(headerX + 0.5, tableStartY)
        ctx.lineTo(headerX + 0.5, tableStartY + TABLE_HEADER_HEIGHT)
        ctx.stroke()
      }
      const textWidth = ctx.measureText(column.label).width
      const textX =
        column.align === 'right' ? headerX + w - CELL_PAD_X - textWidth : headerX + CELL_PAD_X
      ctx.fillText(column.label, textX, tableStartY + TABLE_HEADER_HEIGHT / 2 + 5)
      headerX += w
    })

    let rowY = tableStartY + TABLE_HEADER_HEIGHT
    if (pageRows.length === 0) {
      ctx.font = CELL_FONT
      ctx.fillStyle = '#6e6e73'
      ctx.fillText('暂无数据', tableStartX + CELL_PAD_X, rowY + 24)
      ctx.strokeRect(tableStartX + 0.5, rowY + 0.5, contentWidth - 1, MIN_ROW_HEIGHT - 1)
      rowY += MIN_ROW_HEIGHT
    } else {
      pageRows.forEach((row, rowIndex) => {
        if (rowIndex % 2 === 1) {
          ctx.fillStyle = '#fafafc'
          ctx.fillRect(tableStartX, rowY, contentWidth, row.height)
        }
        ctx.strokeStyle = '#d1d1d6'
        ctx.strokeRect(tableStartX + 0.5, rowY + 0.5, contentWidth - 1, row.height - 1)
        let cellX = tableStartX
        columns.forEach((column, colIndex) => {
          const w = widths[colIndex]
          if (colIndex > 0) {
            ctx.beginPath()
            ctx.moveTo(cellX + 0.5, rowY)
            ctx.lineTo(cellX + 0.5, rowY + row.height)
            ctx.stroke()
          }
          drawCellLines(ctx, row.cells[colIndex], cellX, rowY, w, row.height, column.align)
          cellX += w
        })
        rowY += row.height
      })
    }

    if (pages.length > 1) {
      const label = `${pageIndex + 1} / ${pages.length}`
      ctx.font = META_FONT
      ctx.fillStyle = '#6e6e73'
      const labelWidth = ctx.measureText(label).width
      ctx.fillText(label, logicalWidth - PADDING - labelWidth, rowY + 24)
    }

    blobs.push(await canvasToBlob(canvas))
  }
  return blobs
}
