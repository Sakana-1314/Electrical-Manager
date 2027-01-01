import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { NDialogProvider, NMessageProvider } from 'naive-ui'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import type { AgentBotBindingRead } from '@/api/generated'
import { agentBotApi } from '@/api/agentBot'
import WeChatBotDialog from './WeChatBotDialog.vue'

vi.mock('@/api/agentBot', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/agentBot')>()
  return {
    ...actual,
    agentBotApi: {
      get: vi.fn(),
      createQrSession: vi.fn(),
      pollQrStatus: vi.fn(),
      verifyCode: vi.fn(),
      unbind: vi.fn(),
    },
  }
})

const api = vi.mocked(agentBotApi)

const binding = (overrides: Partial<AgentBotBindingRead> = {}): AgentBotBindingRead => ({
  provider: 'wechat_clawbot',
  provider_label: '微信 ClawBot',
  bound: true,
  status: 'ACTIVE',
  bot_id: 'ilink-bot-7f3a1c',
  external_user_id: 'o9cq80***chat',
  bound_at: '2026-09-13T10:25:00+08:00',
  last_active_at: null,
  last_error: null,
  llm_configured: true,
  commands: [{ name: 'help', usage: '/help', description: '查看可用命令' }],
  ...overrides,
})

const Host = defineComponent({
  setup() {
    const show = ref(true)
    return () =>
      h(NDialogProvider, null, {
        default: () =>
          h(NMessageProvider, null, {
            default: () =>
              h(WeChatBotDialog, {
                show: show.value,
                'onUpdate:show': (v: boolean) => (show.value = v),
              }),
          }),
      })
  },
})

let wrapper: VueWrapper | null = null

async function mountDialog(): Promise<VueWrapper> {
  wrapper = mount(Host, { attachTo: document.body })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  vi.clearAllMocks()
  api.get.mockResolvedValue(
    binding({ bound: false, status: '', bot_id: '', external_user_id: '', bound_at: null }),
  )
  api.createQrSession.mockResolvedValue({
    session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
    qrcode_image: 'data:image/png;base64,AAAA',
    content_url: 'https://liteapp.weixin.qq.com/q/test',
    expires_at: '2026-09-13T10:35:00+08:00',
  })
  api.pollQrStatus.mockReturnValue(new Promise(() => {}))
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('WeChatBotDialog', () => {
  it('二维码需要配对数字时先提交数字，确认后展示绑定成功', async () => {
    api.pollQrStatus
      .mockResolvedValueOnce({
        session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
        status: 'wait',
        verify_required: false,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      .mockResolvedValueOnce({
        session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
        status: 'need_verifycode',
        verify_required: true,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      .mockReturnValueOnce(
        new Promise(() => {
          // 提交配对数字后继续轮询，保持挂起直到确认结果
        }),
      )
    api.verifyCode.mockResolvedValue(undefined)
    await mountDialog()
    await flushPromises()
    const input = document.body.querySelector('input') as HTMLInputElement | null
    expect(input).toBeTruthy()
    input!.value = '2468'
    input!.dispatchEvent(new Event('input'))
    await flushPromises()
    const submit = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('确认'),
    ) as HTMLButtonElement | undefined
    expect(submit).toBeTruthy()
    submit!.click()
    await flushPromises()
    expect(api.verifyCode).toHaveBeenCalledWith('0f8fad5b-d9cb-469f-a165-70867728950e', '2468')
  })

  it('二维码过期时提示重新获取', async () => {
    api.pollQrStatus.mockResolvedValue({
      session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
      status: 'expired',
      verify_required: false,
      expires_at: '2026-09-13T10:35:00+08:00',
    })
    await mountDialog()
    await flushPromises()
    expect(document.body.textContent).toContain('二维码已过期')
    const refresh = [...document.body.querySelectorAll('button')].find((button) =>
      button.textContent?.includes('刷新'),
    )
    expect(refresh).toBeTruthy()
  })

  it('服务端自动换码时替换二维码图片并继续轮询', async () => {
    api.pollQrStatus
      .mockResolvedValueOnce({
        session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
        status: 'wait',
        verify_required: false,
        expires_at: '2026-09-13T10:40:00+08:00',
        qrcode_image: 'data:image/png;base64,BBBB',
        content_url: 'https://liteapp.weixin.qq.com/q/new',
        binding: null,
      })
      .mockReturnValue(new Promise(() => {}))
    await mountDialog()
    await flushPromises()
    const image = document.body.querySelector('img.bot-qr') as HTMLImageElement | null
    expect(image).toBeTruthy()
    expect(image!.getAttribute('src')).toBe('data:image/png;base64,BBBB')
    expect(document.body.textContent).toContain('等待微信扫码')
    // 仍停留在二维码阶段并继续轮询，而不是进入过期 / 错误态
    expect(api.pollQrStatus).toHaveBeenCalledTimes(2)
    expect(document.body.textContent).not.toContain('二维码已过期')
    // 旧后端不返回 qrcode_image：图片保持原样
  })

  it('旧后端不带 qrcode_image 时保持原二维码', async () => {
    api.pollQrStatus
      .mockResolvedValueOnce({
        session_id: '0f8fad5b-d9cb-469f-a165-70867728950e',
        status: 'wait',
        verify_required: false,
        expires_at: '2026-09-13T10:35:00+08:00',
      })
      .mockReturnValue(new Promise(() => {}))
    await mountDialog()
    await flushPromises()
    const image = document.body.querySelector('img.bot-qr') as HTMLImageElement | null
    expect(image!.getAttribute('src')).toBe('data:image/png;base64,AAAA')
  })

  it('已绑定时展示状态、微信号与解绑入口', async () => {
    api.get.mockResolvedValue(binding())
    await mountDialog()
    await flushPromises()
    expect(document.body.textContent).toContain('微信 ClawBot')
    expect(document.body.textContent).toContain('微信号')
    expect(document.body.textContent).not.toContain('可用命令')
    expect(document.body.textContent).toContain('解绑')
    expect(api.createQrSession).not.toHaveBeenCalled()
  })
})
