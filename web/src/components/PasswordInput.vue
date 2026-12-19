<script setup lang="ts">
import { computed } from 'vue'

/**
 * 修改 / 重置密码场景统一使用的密码输入框。
 *
 * 浏览器的密码管理器会按表单结构、历史 name/id 自动填充，容易把登录账号的密码填进
 * 新密码框。这里从三处一起规避：
 * 1. 真实输入框逐字段声明 `autocomplete`（新密码 `new-password`，当前密码 `current-password`）；
 * 2. 在真实输入框前放一组 0 尺寸、绝对定位的 text + password 诱饵输入框吸收误填充；
 * 3. name / id 追加随机后缀，避免被历史字段名匹配。
 * 不依赖 `autocomplete="off"`。
 */
const props = withDefaults(
  defineProps<{
    value: string
    autocomplete: 'current-password' | 'new-password'
    namePrefix?: string
    placeholder?: string
    disabled?: boolean
  }>(),
  {
    namePrefix: 'password',
    placeholder: undefined,
    disabled: false,
  },
)
const emit = defineEmits<{ 'update:value': [value: string] }>()

const ALPHABET = 'abcdefghijklmnopqrstuvwxyz0123456789'

function createRandomSuffix(length = 10): string {
  const values = new Uint32Array(length)
  if (typeof globalThis.crypto?.getRandomValues === 'function') {
    globalThis.crypto.getRandomValues(values)
  } else {
    for (let index = 0; index < length; index += 1) {
      values[index] = Math.floor(Math.random() * 0xffffffff)
    }
  }
  return Array.from(values, (value) => ALPHABET[value % ALPHABET.length]).join('')
}

const suffix = createRandomSuffix()
const fieldId = `${props.namePrefix}-${suffix}`
const decoyTextId = `field-text-${suffix}`
const decoyPasswordId = `field-password-${suffix}`

const inputProps = computed(() => ({
  id: fieldId,
  name: fieldId,
  autocomplete: props.autocomplete,
}))

function update(value: string) {
  emit('update:value', value)
}
</script>

<template>
  <div class="password-input">
    <div class="password-input__decoys" aria-hidden="true">
      <input :id="decoyTextId" :name="decoyTextId" type="text" tabindex="-1" />
      <input :id="decoyPasswordId" :name="decoyPasswordId" type="password" tabindex="-1" />
    </div>
    <n-input
      :value="value"
      type="password"
      show-password-on="click"
      :disabled="disabled"
      :placeholder="placeholder"
      :input-props="inputProps"
      @update:value="update"
    />
  </div>
</template>

<style scoped>
.password-input {
  position: relative;
  width: 100%;
  min-width: 0;
}

/* 诱饵输入框不能 display:none，否则密码管理器会跳过它们继续填真实输入框。
   用绝对定位 + 0 尺寸 + 裁剪隐藏，保留在可被自动填充的 DOM 元素里。 */
.password-input__decoys {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  overflow: hidden;
  pointer-events: none;
}

.password-input__decoys input {
  position: absolute;
  top: 0;
  left: 0;
  width: 0;
  height: 0;
  padding: 0;
  border: 0;
  margin: 0;
}
</style>
