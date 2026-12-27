import { ApiError } from '../api/errors'

export const dayMs = 86_400_000

export function timestamp(offset = 0) {
  return new Date(Date.now() + offset).toISOString()
}

export function seedId(number: number) {
  return `00000000-0000-4000-8000-${String(number).padStart(12, '0')}`
}

export function mockId() {
  // Mock-only IDs also work on plain HTTP LAN previews.
  const bytes = globalThis.crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 15) | 64
  bytes[8] = (bytes[8] & 63) | 128
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

export function invalid(message: string): never {
  throw new ApiError(message, 40001, 400)
}

export function findItem<T>(items: T[], predicate: (item: T) => boolean, label: string): T {
  const item = items.find(predicate)
  if (!item) throw new ApiError(`${label}不存在`, 40401, 404)
  return item
}

export function webUrl(value: string) {
  let url: URL
  try {
    url = new URL(value)
  } catch {
    return invalid('请输入有效的 HTTP 或 HTTPS 链接')
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') invalid('请输入有效的 HTTP 或 HTTPS 链接')
  return url
}

export function matches(query: string | undefined, ...fields: string[]) {
  const term = query?.trim().toLowerCase()
  return !term || fields.some((field) => field.toLowerCase().includes(term))
}

export function pause(ms: number, signal?: AbortSignal): Promise<void> {
  signal?.throwIfAborted()
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', cancel)
      resolve()
    }, ms)
    function cancel() {
      clearTimeout(timer)
      reject(signal?.reason)
    }
    signal?.addEventListener('abort', cancel, { once: true })
  })
}

export function isoWeek(offsetWeeks = 0) {
  const now = new Date()
  const monday = new Date(Date.UTC(now.getFullYear(), now.getMonth(), now.getDate() + offsetWeeks * 7))
  monday.setUTCDate(monday.getUTCDate() - ((monday.getUTCDay() + 6) % 7))
  const thursday = new Date(monday.getTime() + 3 * dayMs)
  const week = Math.ceil((1 + (thursday.getTime() - Date.UTC(thursday.getUTCFullYear(), 0, 1)) / dayMs) / 7)
  return {
    issue_key: `${thursday.getUTCFullYear()}-W${String(week).padStart(2, '0')}`,
    period_start: monday.toISOString().slice(0, 10),
    period_end: new Date(monday.getTime() + 6 * dayMs).toISOString().slice(0, 10),
  }
}
