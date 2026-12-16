import type { AxiosRequestConfig } from 'axios'

import { apiClient } from './client'
import type { AdvancedSettings, AdvancedSettingsWrite } from './generated'

export const systemSettingsApi = {
  advancedSettings: () =>
    apiClient.get<AdvancedSettings>('/system/settings/advanced').then((r) => r.data),
  updateAdvancedSettings: (data: AdvancedSettingsWrite, config?: AxiosRequestConfig) =>
    apiClient.put<AdvancedSettings>('/system/settings/advanced', data, config).then((r) => r.data),
}
