import type { Citation, DocStatus, KnowledgeDocument, SourceType } from '../../types/knowledge'

export const sourceTypes: SourceType[] = ['markdown', 'pdf', 'web', 'rss']
export const sourceNames: Record<SourceType, string> = { markdown: 'Markdown', pdf: 'PDF', rss: 'RSS', web: '网页' }
const statusNames: Record<DocStatus, string> = {
  pending: '待处理', parsing: '解析中', embedding: '向量化中', ready: '已索引', failed: '处理失败',
}

export function documentStatus(document: KnowledgeDocument) {
  return document.status === 'ready' && document.source_type === 'rss' ? '已同步' : statusNames[document.status]
}

export function sourceType(title: string): SourceType {
  if (/\.pdf$/i.test(title)) return 'pdf'
  return /rss/i.test(title) ? 'rss' : 'markdown'
}

export function documentMeta(document: KnowledgeDocument) {
  const { source_type, file_size_bytes, chunk_count } = document
  if (source_type === 'web') return `网页 · ${chunk_count} 个索引片段`
  if (source_type === 'rss') return `RSS · ${chunk_count} 个索引片段`
  const size = file_size_bytes >= 1024 ** 2
    ? `${(file_size_bytes / 1024 ** 2).toFixed(1)} MB`
    : file_size_bytes >= 1024 ? `${Math.round(file_size_bytes / 1024)} KB` : `${file_size_bytes} B`
  return `${sourceNames[source_type]} · ${size}`
}

export function citationLocation(citation: Citation) {
  return [citation.page_no !== null ? `第 ${citation.page_no} 页` : '', citation.heading_path].filter(Boolean).join(' · ')
}

export function clockTime(timestamp: string) {
  return new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(timestamp))
}

export function explain(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback
}

export function isWebUrl(value: string) {
  try {
    return ['http:', 'https:'].includes(new URL(value).protocol)
  } catch {
    return false
  }
}
