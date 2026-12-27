import { ApiError } from '../api/errors'
import type { ApiEnvelope, OperationName, RestInput, RestOutput } from '../types/rest'
import { bookmarkHandlers } from './bookmarks'
import { knowledgeHandlers } from './knowledge'
import { prHandlers } from './prs'
import { reportHandlers } from './reports'
import { reviewHandlers } from './reviews'
import { systemHandlers } from './system'
import { pause } from './utils'

type Handlers = { [Name in OperationName]: (input: RestInput<Name>) => RestOutput<Name> }

const handlers: Handlers = {
  ...systemHandlers,
  ...bookmarkHandlers,
  ...knowledgeHandlers,
  ...reportHandlers,
  ...prHandlers,
  ...reviewHandlers,
}

export async function mockRequest<Name extends OperationName>(
  operation: Name,
  input: RestInput<Name>,
  signal?: AbortSignal,
): Promise<{ body: ApiEnvelope<RestOutput<Name>>; status: number }> {
  await pause(100, signal)
  signal?.throwIfAborted()
  try {
    return { body: { code: 0, data: structuredClone(handlers[operation](input)), msg: 'ok' }, status: 200 }
  } catch (error) {
    if (error instanceof ApiError && error.code !== null) {
      return { body: { code: error.code, data: null, msg: error.message }, status: error.status ?? 500 }
    }
    throw error
  }
}
