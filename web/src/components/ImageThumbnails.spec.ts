import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { FileObject } from '@/api/generated'
import ImageThumbnails from './ImageThumbnails.vue'

const image = (id: string): FileObject => ({
  id,
  original_name: `${id}.png`,
  mime_type: 'image/png',
  size_bytes: 1024,
  width: 100,
  height: 100,
})

describe('ImageThumbnails', () => {
  it('点击缩略图时忽略所在行的整行点击（避免同时打开图片预览与详情）', () => {
    const wrapper = mount(ImageThumbnails, {
      props: { images: [image('file-1')] },
      global: { stubs: { 'n-image': true } },
    })

    expect(wrapper.find('.image-thumbnails').attributes('data-row-click-ignore')).toBe('')
  })
})
