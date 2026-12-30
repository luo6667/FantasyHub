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
  assert.equal(catchUp.due_review_count, 0)
  assert.deepEqual((await request('catchUp')).triggered, [])
  const globalResults = await request('search', { q: 'RAG' })
  assert.ok(globalResults.bookmarks.some((item) => item.title.includes('markitdown')))
  assert.deepEqual(globalResults.documents, [])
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
  assert.ok((await request('listBookmarkTags')).some(({ name, count }) => name === 'Go' && count > 0))
  await request('saveBookmarkTag', { name: 'Golang', previous: 'Go' })
  await request('deleteBookmarkTag', '编排')
  const [updated] = await request('listBookmarks', { purpose: 'tool', q: 'Eino 集成笔记' })
  assert.deepEqual(updated.tags, ['Golang'])
  assert.equal(Object.hasOwn(updated, 'summary'), false)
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

  assert.deepEqual(await request('reviewSources'), [])
  assert.deepEqual(await request('reviewQueue'), [])

  assert.deepEqual(await request('generateReport'), { status: 'queued' })
  assert.equal((await request('latestReport')).status, 'generating')
  await waitFor(events, (event) => event.type === 'report.ready' && event.data.issue_key === report.issue_key)
  assert.equal((await request('latestReport')).status, 'ready')
  await assert.rejects(request('createBookmark', { url: 'file:///example' }), { code: 40001, status: 400 })
})

test('disabling mocks uses HTTP, multipart upload and WebSocket wire paths', async (t) => {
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
    } else if (req.url === '/api/reviews/sources/upload') {
      res.end(JSON.stringify({ code: 0, data: { title: 'notes.md' }, msg: 'ok' }))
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
  const { api: { request, connectRealtime } } = await loadApi(t, false, origin + '/api')

  const query = 'RAG 测试'
  assert.deepEqual(await request('search', { q: query }), { bookmarks: [], documents: [], prs: [] })
  assert.equal(new URL(calls[0].url, origin).searchParams.get('q'), query)
  await assert.rejects(request('reviewExcerpt', 'missing'), { code: 40401, status: 404, message: '不存在' })
  await request('uploadReviewSource', { file: new File(['contents'], 'notes.md'), categories: ['frontend'] })
  const upload = calls.find(({ url }) => url === '/api/reviews/sources/upload')
  assert.match(upload.headers['content-type'], /^multipart\/form-data; boundary=/)
  assert.match(upload.body, /name="file"; filename="notes.md"/)
  assert.match(upload.body, /name="categories"\r\n\r\nfrontend/)
  const received = []
  const close = await connectRealtime((message) => received.push(message))
  t.after(close)
  assert.deepEqual(await waitFor(received, () => true), event)
  assert.ok(calls.some(({ url }) => url === '/api/ws'))
})

test('real-time accepts review source status updates', async (t) => {
  const { vite } = await loadApi(t, true)
  const { parseRealtimeEvent } = await vite.ssrLoadModule('/src/api/event-payloads.ts')
  for (const [type, data] of [
    ['report.failed', { issue_key: '2026-W52' }],
    ['review.source.status', { doc_id: 'A' }],
  ]) {
    const event = { type, ts: new Date().toISOString(), data }
    assert.deepEqual(parseRealtimeEvent(JSON.stringify(event)), event)
  }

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
