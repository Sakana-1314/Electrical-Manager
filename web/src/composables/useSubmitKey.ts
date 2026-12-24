import { ref, type Ref } from 'vue'

export interface SubmitKey {
  /** 当前提交键（未开始时为空串，只读展示用） */
  key: Ref<string>
  /**
   * 取本次提交的键：首次调用生成；
   * 传入内容指纹时，内容变化会自动换新键，内容不变（含超时重试）复用同一个键。
   */
  current: (fingerprint?: unknown) => string
  /** 提交成功后重置：下一次保存是一个新的逻辑请求 */
  reset: () => void
}

function fingerprintOf(value: unknown): string {
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value) ?? String(value)
  } catch {
    return String(value)
  }
}

/**
 * 一次「打开表单 → 保存成功」周期内复用同一个 Idempotency-Key。
 *
 * 与客户端自动重试的区别：axios 重试复用同一份 config，键天然不变；
 * 而弱网下「响应丢了、用户手动再点保存」是一次新的 HTTP 请求，只有表单层持有稳定的键，
 * 服务端才能把第二次提交识别为同一次逻辑请求并重放结果，而不是重复建一条记录。
 *
 * 内容一改就应换新键，否则会命中上一次已完成响应的哈希校验返回 409 IDEMPOTENCY_KEY_REUSED。
 */
export function useSubmitKey(): SubmitKey {
  const key = ref('')
  let lastFingerprint: string | null = null
  function current(fingerprint?: unknown): string {
    if (fingerprint !== undefined) {
      const fp = fingerprintOf(fingerprint)
      if (!key.value || lastFingerprint !== fp) {
        key.value = crypto.randomUUID()
        lastFingerprint = fp
      }
      return key.value
    }
    if (!key.value) key.value = crypto.randomUUID()
    return key.value
  }
  function reset() {
    key.value = ''
    lastFingerprint = null
  }
  return { key, current, reset }
}
