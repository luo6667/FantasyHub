import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { createServer as createHttpServer } from 'node:http'
import { test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { createServer as createViteServer } from 'vite'

async function loadApi(t, useMock, baseUrl = '/api') {
  const previous = [process.env.VITE_USE_MOCK, process.env.VITE_API_BASE_URL]
  process.env.VITE_USE_MOCK = String(useMock)
  process.env.VITE_API_BASE_URL = baseUrl

  let vite
  try {
    vite = await createViteServer({
      configFile: false,
      envFile: false,
      appType: 'custom',
      server: { middlewareMode: true, ws: false, watch: null },
    })
  } finally {
    for (const [index, key] of ['VITE_USE_MOCK', 'VITE_API_BASE_URL'].entries()) {
      if (previous[index] === undefined) delete process.env[key]
      else process.env[key] = previous[index]
    }
  }
  t.after(() => vite.close())
  return { vite, api: await vite.ssrLoadModule('/src/api/index.ts') }
}

async function collect(events) {
  const result = []
  for await (const event of events) result.push(event)
  return result
}

async function waitFor(events, predicate) {
  for (let attempt = 0; attempt < 100; attempt += 1) {
    const event = events.find(predicate)
    if (event) return event
    await delay(25)
  }
  assert.fail('Expected WebSocket event did not arrive')
}

test('mock REST writes and asynchronous events share state across pages', async (t) => {
  const { api: { request, connectRealtime } } = await loadApi(t, true)
  const events = []
  const disconnect = await connectRealtime((event) => events.push(event))
  t.after(disconnect)

  const status = await request('syncStatus')
  assert.deepEqual(Object.keys(status).sort(), ['active_jobs', 'last_synced_at', 'last_synced_human', 'percent', 'state'])
  const catchUp = await request('catchUp')
  assert.deepEqual(catchUp.triggered, ['pr.sync'])
  await waitFor(events, (event) => event.type === 'review.due' && event.data.due_count === catchUp.due_review_count)
  assert.deepEqual((await request('catchUp')).triggered, [])
  assert.equal(events.filter((event) => event.type === 'review.due').length, 1)
  const globalResults = await request('search', { q: 'RAG' })
  assert.ok(globalResults.bookmarks.some((item) => item.title.includes('markitdown')))
  assert.ok(globalResults.documents.some((item) => item.title.includes('RAG')))
  assert.equal((await request('search', { q: '#5123' })).prs[0].repo_full_name, 'ollama/ollama')

  const report = await request('latestReport')
  const pastIssue = (await request('listReports')).find((issue) => issue.issue_key !== report.issue_key)
  const pastReport = await request('getReport', pastIssue.issue_key)
  assert.notEqual(pastReport.ai_summary, report.ai_summary)
  assert.equal(pastReport.issue_no, pastIssue.issue_no)
  const recommendation = report.recommendations[0]
  const saved = await request('bookmarkRecommendation', {
    title: recommendation.title, url: recommendation.url, purpose: 'use', tags: recommendation.tags,
  })
  assert.equal(saved.source, 'report')
  assert.equal((await request('latestReport')).recommendations[0].is_bookmarked, true)
  const found = await request('listBookmarks', { purpose: 'use', q: recommendation.title, limit_per_group: 1 })
  assert.deepEqual(found.map(({ id }) => id), [saved.id])
  assert.equal((await request('bookmarkGroups')).groups.length, 6)
  assert.equal((await waitFor(events, (event) => event.type === 'bookmark.ready' &&
    event.data.bookmark_id === saved.id)).data.status, 'ready')

  const edited = await request('editBookmark', {
    id: saved.id, body: { title: 'Eino 集成笔记', purpose: 'tool', tags: ['Go', '编排'] },
  })
  assert.equal(edited.purpose, 'tool')
  assert.deepEqual(edited.tags, ['Go', '编排'])
  assert.deepEqual(await request('listBookmarks', { purpose: 'use', q: 'Eino 集成笔记' }), [])
  const beforeRetry = events.length
  await request('reEnrichBookmark', saved.id)
  const [processing] = await request('listBookmarks', { purpose: 'tool', q: 'Eino 集成笔记' })
  assert.equal(processing.enrich_status, 'running')
  await waitFor(events, (event) => events.indexOf(event) >= beforeRetry && event.type === 'bookmark.ready' &&
    event.data.bookmark_id === saved.id)
  const [updated] = await request('listBookmarks', { purpose: 'tool', q: 'Eino 集成笔记' })
  assert.equal(updated.enrich_status, 'ready')
  assert.match(updated.summary, /关键词：Go、编排/)
  await request('deleteBookmark', saved.id)
  assert.deepEqual(await request('listBookmarks', { purpose: 'tool', q: 'Eino 集成笔记' }), [])
  assert.equal((await request('latestReport')).recommendations[0].is_bookmarked, false)

  const prEvent = await waitFor(events, (event) => event.type === 'pr.feedback')
  const beforeAck = await request('prOverview')
  assert.ok(beforeAck.feedback.some((item) => item.id === prEvent.data.pr_id))
  await request('ackPr', prEvent.data.pr_id)
  assert.ok(!(await request('listPrs', { filter: 'has_feedback' })).some((item) => item.id === prEvent.data.pr_id))
  const afterAck = await request('prOverview')
  assert.equal(afterAck.counts.has_feedback, beforeAck.counts.has_feedback - 1)
  assert.ok(!afterAck.feedback.some((item) => item.id === prEvent.data.pr_id))
  assert.equal(afterAck.activity_trend.reduce((sum, day) => sum + day.opened, 0), afterAck.total)
  assert.equal(afterAck.activity_trend.reduce((sum, day) => sum + day.merged, 0), afterAck.merged_count)

  const beforeResync = events.length
  await request('syncPrs')
  await waitFor(events, (event) => events.indexOf(event) >= beforeResync &&
    event.type === 'sync.status' && event.data.active_jobs === 0)
  assert.ok(!events.slice(beforeResync).some((event) => event.type === 'pr.feedback'))
  assert.equal((await request('prOverview')).counts.has_feedback, afterAck.counts.has_feedback)

  const file = new File(['# 示例\n\n检索与排序'], '新笔记.md')
  await assert.rejects(request('uploadDocument', file), { code: 40001, status: 400 })
  const tags = { category_ids: ['database', 'ai_agent'], tag_ids: ['rag'] }
  const document = await request('uploadDocument', { file, tags })
  assert.equal(document.status, 'pending')
  assert.deepEqual(document.tags, tags)
  assert.equal((await waitFor(events, (event) => event.type === 'kb.doc.status' &&
    event.data.doc_id === document.id && event.data.status === 'ready')).data.chunk_count, 1)
  assert.deepEqual((await request('listDocuments', { q: '新笔记' }))[0].tags, tags)
  const cards = await request('reviewQueue', { filter: 'due', doc_id: document.id })
  assert.equal(cards.length, 1)
  const schedule = await request('rateCard', { id: cards[0].id, body: { rating: 'remembered' } })
  assert.equal(schedule.interval_days, 7)
  assert.equal(schedule.mastery_state, 'mastered')
  assert.deepEqual(await request('reviewQueue', { filter: 'due', doc_id: document.id }), [])
  assert.equal((await request('reviewStats')).recent_reviews[0].card_id, cards[0].id)
  assert.match((await request('getChunk', cards[0].chunk_id)).content, /检索与排序/)
  await request('deleteDocument', document.id)
  assert.deepEqual(await request('reviewQueue', { doc_id: document.id }), [])
  await assert.rejects(request('getChunk', cards[0].chunk_id), { code: 40401, status: 404 })

  assert.deepEqual(await request('generateReport'), { status: 'queued' })
  assert.equal((await request('latestReport')).status, 'generating')
  await waitFor(events, (event) => event.type === 'report.ready' && event.data.issue_key === report.issue_key)
  assert.equal((await request('latestReport')).status, 'ready')
  await assert.rejects(request('createBookmark', { url: 'file:///example' }), { code: 40001, status: 400 })
})

test('mock chat sends citations and deltas before the review arrives over WebSocket', async (t) => {
  const { api: { request, streamChat, connectRealtime } } = await loadApi(t, true)
  const events = []
  const disconnect = await connectRealtime((event) => events.push(event))
  t.after(disconnect)

  const [doc] = await request('listDocuments', { q: 'RAG' })
  const selected_doc_ids = [doc.id]
  const conversation = await request('createConversation', { selected_doc_ids })
  const input = { conversation_id: conversation.id, selected_doc_ids, question: 'Recall@K 与 NDCG 如何评估检索？' }
  const chat = await collect(streamChat(input))
  assert.equal(chat[0].type, 'citations')
  assert.deepEqual(chat[0].data.citations.map((citation) => citation.doc_id), selected_doc_ids)
  const finished = chat.at(-1)
  assert.equal(finished.type, 'done')
  assert.equal(finished.data.review_status, 'pending')
  assert.equal(chat[0].data.message_id, finished.data.message_id)
  assert.ok(chat.slice(1, -1).length > 1 && chat.slice(1, -1).every(({ type }) => type === 'delta'))
  assert.equal(events.some(({ type }) => type === 'kb.review.ready'), false)

  const pending = await request('listMessages', conversation.id)
  assert.equal(pending[1].review_status, 'pending')
  const review = await waitFor(events, (event) => event.type === 'kb.review.ready' &&
    event.data.message_id === finished.data.message_id)
  assert.equal(review.data.conversation_id, conversation.id)
  assert.equal(review.data.review_result.citation_verified, 1)
  assert.equal((await request('listMessages', conversation.id))[1].review_status, 'ready')
  const messageId = finished.data.message_id
  await request('reviewAction', { id: messageId, body: { action: 'approve' } })
  await request('setFeedback', { id: messageId, body: { feedback: 'up' } })
  await request('saveNote', messageId)
  const reviewed = (await request('listMessages', conversation.id))[1]
  assert.equal(reviewed.review_status, 'approved')
  assert.equal(reviewed.feedback, 'up')
  assert.equal(reviewed.is_saved_note, true)

  const aborted = new AbortController()
  const running = streamChat(input, { signal: aborted.signal })
  assert.equal((await running.next()).value.type, 'citations')
  aborted.abort()
  await assert.rejects(running.next(), { name: 'AbortError' })
  assert.equal((await request('listMessages', conversation.id)).length, 2)
  assert.deepEqual(await collect(streamChat({ ...input, question: '' })), [
    { type: 'error', data: { code: 40001, msg: '问题不能为空' } },
  ])
})

test('SSE parses split UTF-8 and CRLF frames, and reports prematurely closed streams', async (t) => {
  const { vite } = await loadApi(t, true)
  const { readChatEvents } = await vite.ssrLoadModule('/src/api/sse.ts')

  function byteStream(text) {
    const bytes = new TextEncoder().encode(text)
    return new ReadableStream({
      start(controller) {
        for (const byte of bytes) controller.enqueue(Uint8Array.of(byte))
        controller.close()
      },
    })
  }

  const citations = 'event: citations\r\ndata: {"message_id":"id","citations":[]}\r\n\r\n'
  const delta = ': keep-alive\r\n\r\nevent: delta\r\ndata: {\r\ndata: "text":"检索质量"\r\ndata: }\r\n\r\n'
  const done = 'event: done\r\ndata: {"message_id":"id","latency_ms":3,"review_status":"pending"}\r\n\r\n'
  const result = await collect(readChatEvents(byteStream(citations + delta + done)))
  assert.deepEqual(result.map(({ type }) => type), ['citations', 'delta', 'done'])
  assert.equal(result[1].data.text, '检索质量')
  await assert.rejects(collect(readChatEvents(byteStream(citations + delta))), /提前结束/)
  await assert.rejects(collect(readChatEvents(byteStream(delta + done))), /事件顺序/)
})

test('review ratings schedule 1, 3 and 7 days and update the review history', async (t) => {
  const { api: { request } } = await loadApi(t, true)
  const cards = await request('reviewQueue', { filter: 'due' })
  const before = await request('reviewStats')
  const tiers = [
    ['forgot', 1, 'fading'],
    ['vague', 3, 'learning'],
    ['remembered', 7, 'mastered'],
  ]
  for (const [index, [rating, interval, mastery]] of tiers.entries()) {
    const card = cards[index]
    const timestamp = Date.now()
    const result = await request('rateCard', { id: card.id, body: { rating } })
    assert.equal(result.interval_days, interval)
    assert.equal(result.mastery_state, mastery)
    const next = Date.parse(result.next_review_at)
    assert.ok(next >= timestamp + interval * 86_400_000 && next <= Date.now() + interval * 86_400_000)
  }
  const after = await request('reviewStats')
  assert.equal(after.today_progress.reviewed_count, before.today_progress.reviewed_count + tiers.length)
  assert.equal(after.today_progress.due_count, before.today_progress.due_count - tiers.length)
  assert.deepEqual(after.recent_reviews.slice(0, 3).map(({ rating }) => rating), ['remembered', 'vague', 'forgot'])

  const card = cards[3]
  const edited = await request('editCard', { id: card.id, body: { question: '更新后的复习问题', answer: '更新后的答案' } })
  assert.equal(edited.question, '更新后的复习问题')
  assert.equal(edited.answer, '更新后的答案')
  const marked = await request('editCard', { id: card.id, body: { mastery_state: 'mastered' } })
  assert.equal(marked.mastery_state, 'mastered')
  const mastered = await request('reviewQueue', { doc_id: card.doc_id, filter: 'mastered' })
  assert.ok(mastered.some(({ id, question }) => id === card.id && question === '更新后的复习问题'))
})

test('disabling mocks uses HTTP, multipart upload, SSE and WebSocket wire paths', async (t) => {
  const calls = []
  const sockets = new Set()
  const event = { type: 'review.due', ts: new Date().toISOString(), data: { due_count: 18 } }

  const server = createHttpServer(async (req, res) => {
    const parts = []
    for await (const part of req) parts.push(part)
    const body = Buffer.concat(parts).toString()
    calls.push({ method: req.method, url: req.url, headers: req.headers, body })
    res.setHeader('Content-Type', 'application/json')
    if (req.url.startsWith('/api/system/search?')) {
      res.end(JSON.stringify({ code: 0, data: { bookmarks: [], documents: [], prs: [] }, msg: 'ok' }))
    } else if (req.url === '/api/kb/documents/upload') {
      res.end(JSON.stringify({ code: 0, data: { title: 'notes.md' }, msg: 'ok' }))
    } else if (req.url === '/api/kb/chat/stream') {
      const { question } = JSON.parse(body)
      if (question === '模拟断线') {
        res.destroy()
        return
      }
      res.setHeader('Content-Type', 'text/event-stream')
      res.end('event: error\ndata: {"code":50301,"msg":"模型接口超时"}\n\n')
    } else {
      res.writeHead(404)
      res.end(JSON.stringify({ code: 40401, data: null, msg: '不存在' }))
    }
  })

  server.on('upgrade', (req, socket) => {
    sockets.add(socket)
    socket.on('close', () => sockets.delete(socket))
    calls.push({ method: req.method, url: req.url })
    // The local fixture implements the RFC 6455 handshake and sends one small text frame.
    const accept = createHash('sha1').update(req.headers['sec-websocket-key'] + '258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest('base64')
    socket.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n' +
      `Sec-WebSocket-Accept: ${accept}\r\n\r\n`)
    const data = Buffer.from(JSON.stringify(event))
    socket.write(Buffer.concat([Buffer.from([0x81, data.length]), data]))
  })

  await new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(0, '127.0.0.1', resolve)
  })
  t.after(() => {
    for (const socket of sockets) socket.destroy()
    return new Promise((resolve) => server.close(resolve))
  })

  const origin = `http://127.0.0.1:${server.address().port}`
  const previousLocation = globalThis.location
  globalThis.location = new URL(origin)
  t.after(() => { globalThis.location = previousLocation })
  const { api: { request, streamChat, connectRealtime } } = await loadApi(t, false, origin + '/api')

  const query = 'RAG 测试'
  assert.deepEqual(await request('search', { q: query }), { bookmarks: [], documents: [], prs: [] })
  assert.equal(new URL(calls[0].url, origin).searchParams.get('q'), query)
  await assert.rejects(request('getChunk', 'missing'), { code: 40401, status: 404, message: '不存在' })
  await request('uploadDocument', new File(['contents'], 'notes.md'))
  const upload = calls.find(({ url }) => url === '/api/kb/documents/upload')
  assert.match(upload.headers['content-type'], /^multipart\/form-data; boundary=/)
  assert.match(upload.body, /name="file"; filename="notes.md"/)
  const input = { conversation_id: 'sample', question: '测试', selected_doc_ids: [] }
  assert.deepEqual(await collect(streamChat(input)), [{ type: 'error', data: { code: 50301, msg: '模型接口超时' } }])
  const streamCall = calls.find(({ url }) => url === '/api/kb/chat/stream')
  assert.equal(streamCall.method, 'POST')
  assert.deepEqual(JSON.parse(streamCall.body), input)
  await assert.rejects(collect(streamChat({ ...input, question: '模拟断线' })), {
    name: 'ApiError', message: '无法连接到服务，请检查网络或稍后重试。',
  })
  const received = []
  const close = await connectRealtime((message) => received.push(message))
  t.after(close)
  assert.deepEqual(await waitFor(received, () => true), event)
  assert.ok(calls.some(({ url }) => url === '/api/ws'))
})

test('real-time terminal events and selected documents survive a reindex', async (t) => {
  const { vite } = await loadApi(t, true)
  const { parseRealtimeEvent } = await vite.ssrLoadModule('/src/api/event-payloads.ts')
  for (const [type, data] of [
    ['report.failed', { issue_key: '2026-W52' }],
    ['review.cards.ready', { doc_id: 'A' }],
  ]) {
    const event = { type, ts: new Date().toISOString(), data }
    assert.deepEqual(parseRealtimeEvent(JSON.stringify(event)), event)
  }
  const { useKnowledgeDocuments } = await vite.ssrLoadModule('/src/views/knowledge/useKnowledgeDocuments.ts')
  const { createSSRApp, h } = await import('vue')
  const { renderToString } = await import('vue/server-renderer')
  await renderToString(createSSRApp({
    setup() {
      const state = useKnowledgeDocuments()
      const setStatus = status => { state.documents.value = [{ id: 'A', status }, { id: 'B', status: 'ready' }] }
      setStatus('ready')
      state.toggle('A')
      setStatus('embedding')
      assert.equal(state.scopeUnavailable.value, true)
      setStatus('ready')
      assert.deepEqual(state.selected.value, ['A'])
      assert.equal(state.scopeUnavailable.value, false)
      return () => h('div')
    },
  }))
})

test('weekly report uses the local calendar at the Monday boundary', async (t) => {
  const { vite } = await loadApi(t, true)
  const { isCurrentIssue } = await vite.ssrLoadModule('/src/views/reports/presentation.ts')
  const { isoWeek } = await vite.ssrLoadModule('/src/mocks/utils.ts')
  const previous = process.env.TZ
  process.env.TZ = 'Asia/Shanghai'
  t.after(() => {
    if (previous === undefined) delete process.env.TZ
    else process.env.TZ = previous
  })
  t.mock.timers.enable({ apis: ['Date'], now: Date.parse('2026-12-28T01:00:00+08:00') })
  assert.equal(isoWeek().period_start, '2026-12-28')
  assert.equal(isCurrentIssue({ period_start: '2026-12-28', period_end: '2027-01-03' }), true)
})
