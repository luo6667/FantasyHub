import type { ChatEvent } from '../types/events'
import type { ChatRequest } from '../types/knowledge'
import { apiUrl, useMock } from './config'
import { ApiError, connectionErrorMessage, unwrap } from './errors'
import { parseChatEvent } from './event-payloads'

function readFrame(frame: string): ChatEvent | undefined {
  let type = 'message'
  const data: string[] = []
  for (const line of frame.split('\n')) {
    if (line.startsWith('event:')) type = line.slice(6).replace(/^ /, '')
    else if (line === 'data' || line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''))
  }
  if (!data.length) return undefined
  return parseChatEvent(type, data.join('\n'))
}

export async function* readChatEvents(stream: ReadableStream<Uint8Array>, signal?: AbortSignal): AsyncGenerator<ChatEvent> {
  const reader = stream.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let messageId: string | undefined
  const cancel = () => { void reader.cancel(signal?.reason).catch(() => {}) }
  signal?.addEventListener('abort', cancel, { once: true })

  try {
    for (;;) {
      signal?.throwIfAborted()
      const { done, value } = await reader.read()
      signal?.throwIfAborted()
      buffer += decoder.decode(value, { stream: !done })
      buffer = buffer.replace(/\r\n|\r(?!$)/g, '\n')
      if (done && buffer.endsWith('\r')) buffer = buffer.slice(0, -1) + '\n'

      for (let boundary = buffer.indexOf('\n\n'); boundary !== -1; boundary = buffer.indexOf('\n\n')) {
        signal?.throwIfAborted()
        const frame = buffer.slice(0, boundary)
        buffer = buffer.slice(boundary + 2)
        const event = readFrame(frame)
        if (!event) continue

        if (event.type === 'citations') {
          if (messageId !== undefined) throw new ApiError('SSE 收到了重复的引用事件')
          messageId = event.data.message_id
        } else if (event.type !== 'error' && (messageId === undefined ||
            (event.type === 'done' && event.data.message_id !== messageId))) {
          throw new ApiError('SSE 问答事件顺序或消息 ID 无效')
        }

        yield event
        if (event.type === 'done' || event.type === 'error') return
      }
      if (done) throw new ApiError('回答流提前结束')
    }
  } finally {
    signal?.removeEventListener('abort', cancel)
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}

export async function* streamChat(input: ChatRequest, options: { signal?: AbortSignal } = {}): AsyncGenerator<ChatEvent> {
  const { signal } = options
  signal?.throwIfAborted()

  if (useMock) {
    const { mockChatStream } = await import('../mocks/chat')
    signal?.throwIfAborted()
    yield* readChatEvents(mockChatStream(input, signal), signal)
    return
  }

  let response: Response
  try {
    response = await fetch(apiUrl('/kb/chat/stream'), {
      method: 'POST',
      headers: { Accept: 'text/event-stream', 'Content-Type': 'application/json' },
      body: JSON.stringify(input),
      signal,
    })
  } catch (error) {
    signal?.throwIfAborted()
    if (error instanceof TypeError) throw new ApiError(connectionErrorMessage)
    throw error
  }
  if (!response.ok) {
    const error = await response.json().catch(() => null)
    signal?.throwIfAborted()
    unwrap(error, response.status)
  }
  if (response.headers.get('content-type')?.split(';')[0].trim().toLowerCase() !== 'text/event-stream' || !response.body) {
    await response.body?.cancel()
    throw new ApiError('服务端未返回 SSE 回答流', null, response.status)
  }

  yield* readChatEvents(response.body, signal)
}
