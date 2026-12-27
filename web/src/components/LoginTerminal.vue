<template>
  <div class="brand-terminal" aria-hidden="true">
    <div class="brand-terminal__bar">
      <i></i><i></i><i></i>
      <span>电气无忧 Copilot · AI</span>
    </div>
    <div class="terminal">
      <div :key="sceneKey" class="terminal__scene">
        <p class="terminal__line terminal__line--ask">
          <span class="terminal__prompt">›</span>
          <span class="terminal__text">{{ typedAsk }}</span>
          <span v-if="phase === 'ask'" class="terminal__caret"></span>
        </p>
        <p v-if="phase === 'thinking'" class="terminal__line terminal__thinking">
          <span class="terminal__spinner"></span>
          <span>Thinking…</span>
        </p>
        <p
          v-else-if="phase === 'answer' || phase === 'hold'"
          class="terminal__line terminal__line--answer"
        >
          <span class="terminal__bullet"></span>
          <span class="terminal__text">{{ typedAnswer }}</span>
          <span v-if="phase === 'answer'" class="terminal__caret"></span>
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'

export interface TerminalScene {
  ask: string
  answer: string
}

type TerminalPhase = 'ask' | 'thinking' | 'answer' | 'hold'

const props = defineProps<{ scenes: TerminalScene[] }>()

const sceneKey = ref(0)
const typedAsk = ref('')
const typedAnswer = ref('')
const phase = ref<TerminalPhase>('ask')

/** 系统开启「减少动态效果」时不再逐字打字，直接展示整段对话。 */
const reduceMotion =
  typeof window !== 'undefined' &&
  typeof window.matchMedia === 'function' &&
  window.matchMedia('(prefers-reduced-motion: reduce)').matches

/** 当前这一轮对话挂着的定时器；卸载或切到下一轮时统一清掉。 */
let timers: number[] = []
let disposed = false

/**
 * 随机轮播用的「洗牌袋」：每轮把全部场景洗一次，依次取完再重新洗牌，
 * 避免同一段连续播放两次。
 */
let bag: number[] = []
let lastPicked = -1

function nextSceneIndex(): number {
  if (props.scenes.length === 0) return 0
  if (bag.length === 0) {
    bag = props.scenes.map((_, index) => index)
    for (let i = bag.length - 1; i > 0; i -= 1) {
      const j = Math.floor(Math.random() * (i + 1))
      ;[bag[i], bag[j]] = [bag[j], bag[i]]
    }
    if (bag.length > 1 && bag[0] === lastPicked) {
      ;[bag[0], bag[1]] = [bag[1], bag[0]]
    }
  }
  const index = bag.shift() ?? 0
  lastPicked = index
  return index
}

function clearTimers(): void {
  for (const timer of timers) window.clearTimeout(timer)
  timers = []
}

/** 逐字写入一段文本；回调里只写响应式变量，避免模板里做字符串拼接。 */
function typeText(
  text: string,
  write: (value: string) => void,
  done: () => void,
  speed: number,
): void {
  let index = 0
  const step = (): void => {
    index += 1
    write(text.slice(0, index))
    if (index < text.length) {
      timers.push(window.setTimeout(step, speed))
      return
    }
    done()
  }
  step()
}

/** 播放当前场景：先打用户的问题，停一下显示 Thinking，再打 AI 的回答，停几秒后换下一轮。 */
function playScene(): void {
  clearTimers()
  if (disposed) return

  sceneKey.value += 1
  typedAsk.value = ''
  typedAnswer.value = ''
  phase.value = 'ask'
  const current = props.scenes[nextSceneIndex()]
  if (!current) return

  if (reduceMotion) {
    typedAsk.value = current.ask
    typedAnswer.value = current.answer
    phase.value = 'hold'
    timers.push(window.setTimeout(advance, 6000))
    return
  }

  typeText(
    current.ask,
    (value) => {
      typedAsk.value = value
    },
    () => {
      phase.value = 'thinking'
      timers.push(
        window.setTimeout(() => {
          phase.value = 'answer'
          typeText(
            current.answer,
            (value) => {
              typedAnswer.value = value
            },
            () => {
              phase.value = 'hold'
              timers.push(window.setTimeout(advance, 3600))
            },
            42,
          )
        }, 900),
      )
    },
    78,
  )
}

function advance(): void {
  if (disposed) return
  playScene()
}

onMounted(playScene)

onBeforeUnmount(() => {
  disposed = true
  clearTimers()
})
</script>

<style scoped>
.brand-terminal {
  margin-top: auto;
  border: 1px solid var(--login-brand-border);
  border-radius: 14px;
  background: var(--login-brand-surface);
  box-shadow: 0 24px 60px rgb(0 0 0 / 45%);
  backdrop-filter: blur(10px);
  animation: terminal-rise 0.8s 0.12s cubic-bezier(0.22, 1, 0.36, 1) both;
}

.brand-terminal__bar {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--login-brand-border);
}

.brand-terminal__bar i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: rgb(255 255 255 / 18%);
}

.brand-terminal__bar i:first-child {
  /* 窗口控制圆点沿用 Apple 系统的红 / 黄 / 绿 */
  background: #ff5f57;
}

.brand-terminal__bar i:nth-child(2) {
  background: #febc2e;
}

.brand-terminal__bar i:nth-child(3) {
  background: #28c840;
}

.brand-terminal__bar span {
  margin-left: 6px;
  color: var(--login-brand-faint);
  font-family: var(--login-brand-mono);
  font-size: 10px;
  letter-spacing: 0.12em;
}

.terminal {
  box-sizing: border-box;
  height: 92px;
  padding: 12px 18px 14px;
  overflow: hidden;
}

.terminal__scene {
  display: flex;
  flex-direction: column;
  gap: 7px;
  animation: terminal-in 0.36s cubic-bezier(0.22, 1, 0.36, 1) both;
}

.terminal__line {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin: 0;
  color: var(--login-brand-muted);
  font-family: var(--login-brand-mono);
  font-size: 12px;
  line-height: 1.6;
}

.terminal__prompt {
  flex: none;
  color: var(--login-brand-accent);
}

.terminal__bullet {
  flex: none;
  width: 6px;
  height: 6px;
  margin-top: 6px;
  border-radius: 50%;
  background: var(--login-brand-accent-2);
}

.terminal__text {
  min-width: 0;
  color: rgb(235 235 245 / 82%);
  white-space: pre-wrap;
}

.terminal__line--answer .terminal__text {
  color: var(--login-brand-muted);
}

.terminal__thinking {
  color: var(--login-brand-faint);
}

.terminal__spinner {
  flex: none;
  width: 10px;
  height: 10px;
  margin-top: 4px;
  border: 1.5px solid rgb(255 204 0 / 35%);
  border-top-color: #ffcc00;
  border-radius: 50%;
  animation: terminal-spin 1.2s linear infinite;
}

.terminal__caret {
  flex: none;
  width: 6px;
  height: 12px;
  margin-top: 3px;
  border-radius: 1px;
  background: var(--login-brand-muted);
  animation: terminal-blink 1s step-end infinite;
}

@keyframes terminal-rise {
  from {
    opacity: 0;
    transform: translateY(12px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes terminal-in {
  from {
    opacity: 0;
    transform: translateY(4px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}

@keyframes terminal-spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes terminal-blink {
  50% {
    opacity: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .brand-terminal,
  .terminal__scene,
  .terminal__spinner,
  .terminal__caret {
    animation: none;
  }
}
</style>
