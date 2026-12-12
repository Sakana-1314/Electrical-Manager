import { computed, ref, type ComputedRef } from 'vue'

export type FormValues = Record<string, unknown>

export interface FormDiff {
  /** 与打开时快照相比发生变化的字段名 */
  changedKeys: ComputedRef<string[]>
  /** 本次修改了几个字段（按钮上的数字） */
  changedCount: ComputedRef<number>
  /** 是否有未保存修改（关闭守卫用） */
  isDirty: ComputedRef<boolean>
  /** 保存成功 / 回填表单后刷新基准 */
  markClean: () => void
}

export interface FormDiffOptions {
  /** 不参与比较的字段（如 version、updated_at 这类服务端列） */
  ignore?: string[]
}

/** 稳定序列化：键序由调用方固定（返回对象的字面量顺序），这里只负责值级比较。 */
function serialize(value: unknown): string {
  if (value === undefined) return 'null'
  return JSON.stringify(value)
}

/**
 * 按「打开时快照 vs 当前值」计算本次修改了哪些字段。
 *
 * 与 `watch(deep)` 相比：回填表单时 watcher 的刷新时序可能把加载当成用户修改，
 * 这里只在打开 / 保存成功时显式 `markClean()`，不会误判。
 *
 * 用法：
 *   const diff = useFormDiff(() => ({ name: form.name, image_ids: images.value.map(i => i.id) }))
 *   diff.changedCount // 模板里显示「修改（n）」
 *   diff.isDirty      // 传给 useMaskCloseGuard
 */
export function useFormDiff(getValues: () => FormValues, options: FormDiffOptions = {}): FormDiff {
  const ignore = new Set(options.ignore ?? [])
  const baseline = ref(serialize(prune(getValues(), ignore)))

  const changedKeys = computed(() => {
    let base: FormValues
    try {
      base = JSON.parse(baseline.value) as FormValues
    } catch {
      base = {}
    }
    const current = prune(getValues(), ignore)
    return Object.keys(current).filter((key) => serialize(current[key]) !== serialize(base[key]))
  })

  const changedCount = computed(() => changedKeys.value.length)
  const isDirty = computed(() => changedCount.value > 0)

  function markClean() {
    baseline.value = serialize(prune(getValues(), ignore))
  }

  return { changedKeys, changedCount, isDirty, markClean }
}

function prune(values: FormValues, ignore: Set<string>): FormValues {
  if (ignore.size === 0) return values
  const out: FormValues = {}
  for (const [key, value] of Object.entries(values)) {
    if (!ignore.has(key)) out[key] = value
  }
  return out
}
