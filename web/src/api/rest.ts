import axios from 'axios'
import type { OperationName, RestInput, RestOutput } from '../types/rest'
import { apiUrl, useMock } from './config'
import { ApiError, connectionErrorMessage, unwrap } from './errors'
import { routes } from './routes'

const client = axios.create({
  baseURL: apiUrl(''),
  headers: { Accept: 'application/json' },
  timeout: 15_000,
  validateStatus: () => true,
})

export async function request<Name extends OperationName>(
  operation: Name,
  input: RestInput<Name>,
  options: { signal?: AbortSignal } = {},
): Promise<RestOutput<Name>> {
  const { signal } = options
  signal?.throwIfAborted()

  if (useMock) {
    const { mockRequest } = await import('../mocks/rest')
    const { body, status } = await mockRequest(operation, input, signal)
    return unwrap<RestOutput<Name>>(body, status)
  }

  try {
    const { data, status } = await client.request<unknown>({ ...routes[operation](input), signal })
    return unwrap<RestOutput<Name>>(data, status)
  } catch (error) {
    if (signal?.aborted) signal.throwIfAborted()
    if (axios.isAxiosError(error)) {
      if (error.code === 'ERR_NETWORK') throw new ApiError(connectionErrorMessage)
      if (error.code === 'ECONNABORTED') throw new ApiError('请求超时，请稍后重试。')
      throw new ApiError(error.message, null, error.response?.status)
    }
    throw error
  }
}
