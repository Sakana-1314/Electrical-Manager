/**
 * 列表数据失效标记：mutation 成功后递增版本号，keepAlive 列表页在 onActivated 时据此决定是否重新加载。
 *
 * 不需要响应式：只在激活时同步读取比较。
 */
const versions = new Map<string, number>()

export function markListStale(...keys: string[]): void {
  for (const key of keys) {
    versions.set(key, (versions.get(key) ?? 0) + 1)
  }
}

export function listVersion(key: string): number {
  return versions.get(key) ?? 0
}
