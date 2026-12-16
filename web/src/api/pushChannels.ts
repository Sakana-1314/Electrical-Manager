import { apiClient } from './client'
import type {
  PushChannelCreate,
  PushChannelRead,
  PushChannelTestRead,
  PushChannelUpdate,
  PushEventsRead,
} from './generated'

/** 管理端自定义推送渠道（钉钉 / 飞书 WebHook）：凭证解密回显。 */
export const pushChannelApi = {
  list: () => apiClient.get<PushChannelRead[]>('/system/push-channels').then((r) => r.data),
  events: () => apiClient.get<PushEventsRead>('/system/push-events').then((r) => r.data),
  create: (payload: PushChannelCreate) =>
    apiClient.post<PushChannelRead>('/system/push-channels', payload).then((r) => r.data),
  update: (id: number, payload: PushChannelUpdate) =>
    apiClient.patch<PushChannelRead>(`/system/push-channels/${id}`, payload).then((r) => r.data),
  remove: (id: number) => apiClient.delete<void>(`/system/push-channels/${id}`),
  test: (id: number) =>
    apiClient.post<PushChannelTestRead>(`/system/push-channels/${id}/test`).then((r) => r.data),
}
