type Inline = { text: string; citation?: number; strong?: boolean; code?: boolean }
export type AnswerBlock =
  | { kind: 'paragraph' | 'heading' | 'quote' | 'code'; text: string }
  | { kind: 'table'; header: string[]; rows: string[][] }
  | { kind: 'list'; ordered: boolean; rows: string[] }

export function inlineText(text: string): Inline[] {
  return text.split(/(\[\d+\]|\*\*[^*\n]+\*\*|`[^`\n]+`)/g).filter(Boolean).map((value) => {
    const citation = /^\[(\d+)\]$/.exec(value)
    if (citation) return { text: value, citation: Number(citation[1]) }
    if (value.startsWith('**') && value.endsWith('**') && value.length > 4) return { text: value.slice(2, -2), strong: true }
    if (value.startsWith('`') && value.endsWith('`') && value.length > 2) return { text: value.slice(1, -1), code: true }
    return { text: value }
  })
}

const tableColumns = (line: string) => line.trim().replace(/^\||\|$/g, '').split('|').map((value) => value.trim())
const listMarker = /^(\d+\.|[-*+])\s+(.+)$/

export function answerBlocks(content: string): AnswerBlock[] {
  const lines = content.replace(/\r\n/g, '\n').split('\n')
  const blocks: AnswerBlock[] = []

  for (let index = 0; index < lines.length; index += 1) {
    const line = lines[index].trim()
    if (!line) continue

    if (line.startsWith('```')) {
      const code: string[] = []
      while (index + 1 < lines.length && !lines[index + 1].trim().startsWith('```')) code.push(lines[++index])
      if (index + 1 < lines.length) index += 1
      blocks.push({ kind: 'code', text: code.join('\n') })
    } else if (line.includes('|') && /^\s*\|?\s*:?-{3,}:?\s*\|/.test(lines[index + 1] ?? '')) {
      const header = tableColumns(line)
      const rows: string[][] = []
      index += 1
      while (lines[index + 1]?.includes('|')) rows.push(tableColumns(lines[++index]))
      blocks.push({ kind: 'table', header, rows })
    } else if (listMarker.test(line)) {
      const first = listMarker.exec(line)!
      const ordered = /^\d/.test(first[1])
      const rows = [first[2]]
      let next = listMarker.exec(lines[index + 1]?.trim() ?? '')
      while (next && /^\d/.test(next[1]) === ordered) {
        rows.push(next[2])
        index += 1
        next = listMarker.exec(lines[index + 1]?.trim() ?? '')
      }
      blocks.push({ kind: 'list', ordered, rows })
    } else if (line.startsWith('>')) {
      const quote = [line.replace(/^>\s?/, '')]
      while (lines[index + 1]?.trimStart().startsWith('>')) quote.push(lines[++index].trimStart().replace(/^>\s?/, ''))
      blocks.push({ kind: 'quote', text: quote.join('\n') })
    } else {
      const heading = /^#{1,6}\s+(.+)$/.exec(line)
      blocks.push(heading ? { kind: 'heading', text: heading[1] } : { kind: 'paragraph', text: line })
    }
  }
  return blocks
}
