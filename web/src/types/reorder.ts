/** 调整顺序弹窗里的一行：id 用于回写，title / subtitle 只做展示。 */
export interface ReorderItem {
  id: number | string
  title: string
  subtitle?: string
}
