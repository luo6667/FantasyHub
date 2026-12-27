import type { ConversationMessage, ConversationSnapshot } from '../types/knowledge'
import { ApiError, isRecord } from '../api/errors'

const prefix = 'fantasy-hub:mock-share:'

export function saveMockShare(token: string, title: string, messages: ConversationMessage[]) {
  const snapshot: ConversationSnapshot = { title, messages }
  try {
    localStorage.setItem(prefix + token, JSON.stringify(snapshot))
  } catch {
    throw new ApiError('浏览器无法保存本地分享快照', 50001, 500)
  }
}

export function readMockShare(token: string): ConversationSnapshot | undefined {
  try {
    const snapshot: unknown = JSON.parse(localStorage.getItem(prefix + token) ?? 'null')
    if (!isRecord(snapshot) || typeof snapshot.title !== 'string' || !Array.isArray(snapshot.messages)) return undefined
    return snapshot as unknown as ConversationSnapshot
  } catch {
    return undefined
  }
}
