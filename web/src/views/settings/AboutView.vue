<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { versionApi } from '@/api/version'
import { buildTime } from '@/config/env'
import { formatShanghaiTime } from '@/utils/time'

const buildTimeLabel = formatShanghaiTime(buildTime)
const backendBuildTimeLabel = ref('—')
onMounted(async () => {
  try {
    const info = await versionApi.get()
    backendBuildTimeLabel.value = formatShanghaiTime(info.build_time ?? undefined)
  } catch {
    backendBuildTimeLabel.value = '—'
  }
})
</script>

<template>
  <div class="page">
    <n-card class="data-card about-card" :bordered="false">
      <section class="product-overview">
        <div class="product-mark">电气无忧</div>
        <div class="product-copy">
          <h2>电气无忧</h2>
          <p>电气车间业务管理系统：以库存、申购计划和采购跟踪起步，逐步扩展到其他电气业务。</p>
        </div>
        <n-tag :bordered="false" round type="success">内部使用</n-tag>
      </section>

      <n-divider />

      <section class="about-section">
        <div class="section-heading">
          <h3>版权信息</h3>
        </div>
        <div class="copyright-panel">
          <p>本系统为华星镍业检修维护部电气自动化车间设计。</p>
          <p>
            项目仓库：
            <a
              href="https://github.com/Sakana-1314/Electrical-Manager"
              target="_blank"
              rel="noopener noreferrer"
            >
              github.com/Sakana-1314/Electrical-Manager
            </a>
          </p>
          <p>
            版权归
            <a href="https://github.com/Sakana-1314" target="_blank" rel="noopener noreferrer">
              github.com/Sakana-1314
            </a>
            所有。
          </p>
          <p>前端构建时间：{{ buildTimeLabel }}</p>
          <p>后端构建时间：{{ backendBuildTimeLabel }}</p>
        </div>
      </section>
    </n-card>
  </div>
</template>

<style scoped>
.about-card :deep(.n-card__content) {
  padding: 24px 28px;
}

.product-overview {
  display: flex;
  align-items: center;
  gap: 18px;
}

.product-mark {
  display: grid;
  width: 64px;
  height: 64px;
  flex: none;
  place-items: center;
  border: 1px solid var(--color-primary-border);
  border-radius: 14px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-size: 13px;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.product-copy {
  min-width: 0;
  flex: 1;
}

.product-copy h2,
.section-heading h3 {
  margin: 0;
  color: var(--color-text-strong);
}

.product-copy h2 {
  font-size: 20px;
  font-weight: 650;
}

.product-copy p,
.copyright-panel p {
  margin: 0;
  color: var(--color-text-muted);
  line-height: 1.7;
}

.product-copy p {
  margin-top: 6px;
}

.section-heading {
  margin-bottom: 14px;
}

.section-heading h3 {
  font-size: 16px;
  font-weight: 600;
}

.copyright-panel {
  font-size: 13px;
  padding: 16px 18px;
  padding: 16px 18px;
  border-left: 3px solid var(--color-primary);
  border-radius: 0 10px 10px 0;
  background: var(--color-surface-soft);
}

.copyright-panel p + p {
  margin-top: 3px;
}

.copyright-panel a {
  color: var(--color-primary);
  font-weight: 600;
}

.copyright-panel a:hover {
  text-decoration: underline;
}
</style>
