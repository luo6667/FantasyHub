import { knowledgeCategories, type DocumentTags, type KnowledgeTag } from '../types/knowledge'
import { documents } from './seed-knowledge'
import { findItem, invalid, mockId, timestamp } from './utils'

const tags: KnowledgeTag[] = [
  { id: 'leetcode', name: 'LeetCode' },
  { id: 'codetop', name: 'CodeTop' },
  { id: 'typescript', name: 'TypeScript' },
  { id: 'rag', name: 'RAG' },
]

function tagById(id: string) {
  return findItem(tags, tag => tag.id === id, '子标签')
}

export function validateDocumentTags(input?: DocumentTags): DocumentTags {
  const category_ids = [...new Set(input?.category_ids)]
  if (!category_ids.length || category_ids.some(id => !Object.hasOwn(knowledgeCategories, id))) {
    invalid('请选择至少一个有效的总标签')
  }
  const tag_ids = [...new Set(input?.tag_ids)]
  tag_ids.forEach(tagById)
  return { category_ids, tag_ids }
}

export function listKnowledgeTags() {
  return structuredClone(tags)
}

export function saveKnowledgeTag(value: string, id?: string) {
  const name = value.trim()
  if (!name) invalid('请输入子标签名称')
  if (tags.some(tag => tag.id !== id && tag.name.toLowerCase() === name.toLowerCase())) {
    invalid('已存在同名子标签')
  }
  if (id) {
    const tag = tagById(id)
    tag.name = name
    return { ...tag }
  }
  const tag = { id: mockId(), name }
  tags.push(tag)
  return { ...tag }
}

export function deleteKnowledgeTag(id: string) {
  tags.splice(tags.indexOf(tagById(id)), 1)
  for (const document of documents) {
    if (!document.tags?.tag_ids.includes(id)) continue
    document.tags.tag_ids = document.tags.tag_ids.filter(tagId => tagId !== id)
    document.updated_at = timestamp()
  }
  return listKnowledgeTags()
}

export function updateDocumentTags(id: string, input: DocumentTags) {
  const document = findItem(documents, item => item.id === id, '文档')
  document.tags = validateDocumentTags(input)
  document.updated_at = timestamp()
}
