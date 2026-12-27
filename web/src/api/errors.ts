export class ApiError extends Error {
  constructor(message: string, readonly code: number | null = null, readonly status?: number) {
    super(message)
    this.name = 'ApiError'
  }
}

export const connectionErrorMessage = '无法连接到服务，请检查网络或稍后重试。'

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function unwrap<T>(envelope: unknown, status = 200): T {
  if (!isRecord(envelope) || typeof envelope.code !== 'number' ||
      typeof envelope.msg !== 'string' || !('data' in envelope)) {
    throw new ApiError(status >= 400 ? `请求失败（HTTP ${status}）` : '响应格式不符合 API 契约', null, status)
  }

  if (envelope.code !== 0 || status < 200 || status >= 300) {
    throw new ApiError(envelope.msg, envelope.code || null, status)
  }

  return envelope.data as T
}
