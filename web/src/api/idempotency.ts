import type { AxiosRequestConfig } from 'axios'

/**
 * 表单提交的幂等配置：把 `useSubmitKey()` 生成的键放进请求头。
 *
 * 服务端按「项目 + 用户 + 方法 + 路径 + 键」去重；同一次逻辑提交在用户手动重试时
 * 仍然命中同一条记录（重放原响应），不会重复写入。
 */
export function submitConfig(key: string): AxiosRequestConfig {
  return { headers: { 'Idempotency-Key': key } }
}
