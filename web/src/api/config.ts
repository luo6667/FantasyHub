export const useMock = import.meta.env.VITE_USE_MOCK !== 'false'

const apiBaseUrl = (import.meta.env.VITE_API_BASE_URL || '/api').replace(/\/+$/, '')

export function apiUrl(path: string): string {
  return apiBaseUrl + path
}
