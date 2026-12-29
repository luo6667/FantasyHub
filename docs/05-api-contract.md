# 05 · API 契约（五页 REST + SSE + WebSocket）

> **唯一契约源**：`GPT-Backend` 与 `GPT-Frontend` 均须严格遵循本文档，联调以本文档为准。

## 1. 通用约定

- **Base URL**：`/api`（本地默认 `http://127.0.0.1:8080/api`）
- **统一响应包**：
  ```json
  { "code": 0, "data": {}, "msg": "ok" }
  ```
  - `code = 0` 成功；非 `0` 失败（如 `40001` 参数错误、`40401` 不存在、`50001` 服务内部错误、`50301` 外部 AI/GitHub 调用失败）
- **命名规范**：JSON 字段统一 `snake_case`，时间统一 `RFC3339`（如 `2026-12-26T15:30:00+08:00`）。

## 2. 全局枚举

| 枚举 | 取值 | 中文映射 |
| --- | --- | --- |
| `purpose` | `learn` / `use` / `reference` / `interview` / `inspire` / `tool` | 想学 / 想用 / 参考 / 面试 / 灵感 / 工具 |
| `doc_status` | `pending` / `parsing` / `embedding` / `ready` / `failed` | 待处理 / 解析中 / 向量化中 / 已索引 / 失败 |
| `source_type` | `markdown` / `pdf` / `rss` / `web` | Markdown / PDF / RSS / 网页 |
| `review_rating` | `forgot` / `vague` / `remembered` | 忘记(1天) / 模糊记得(3天) / 记得(7天) |
| `mastery_state` | `new` / `learning` / `fading` / `mastered` | 新卡片 / 学习中 / 即将遗忘 / 已掌握 |
| `pr_filter` | `all` / `pending_review` / `has_feedback` / `ci_failed` / `merged` | 全部 / 待评审 / 有反馈 / CI 失败 / 已合并 |

---

## 3. 系统 / 同步 / 启动补偿

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/system/sync-status` | 顶部右侧同步胶囊数据：`{percent, state, last_synced_at, last_synced_human, active_jobs}` |
| `POST` | `/api/system/catch-up` | 打开工作台触发启动补偿检测（PR 超 15 分钟 / 本周周报未生成 / 今日复习提醒），返回 `{triggered: ["pr.sync", "report.weekly"], due_review_count: 18}` |
| `GET` | `/api/system/search?q=` | 顶部全局搜索（跨收藏、知识库文档、PR 轻量聚合结果） |

---

## 4. 页面一：收藏（Bookmarks）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/bookmarks` | 列表查询。Query：`purpose`（可选）、`q`、`sort=updated_at`、`limit_per_group` |
| `GET` | `/api/bookmarks/groups` | 首页六大用途分组视图：返回 `{stats: {group_count, total, week_new, ai_summarized_pct}, groups: [{purpose, count, ai_summary, items:[]}]}` |
| `POST` | `/api/bookmarks` | 新增收藏（网页粘贴或插件一键收藏）。Body：`{url, title?, purpose?, source?, selected_text?}`；立即入库并返回，同时投递 MQ `bookmark.enrich` |
| `PATCH` | `/api/bookmarks/:id` | 修改用途 / 标题 / 标签 |
| `DELETE` | `/api/bookmarks/:id` | 删除收藏 |
| `POST` | `/api/bookmarks/:id/re-enrich` | 重新抓取正文并触发 AI 摘要/标签 |
| `GET` | `/api/bookmarks/daily-digest` | 获取“AI 今日整理”横幅数据 |

---

## 5. 页面二：知识库（Knowledge Base）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/kb/documents` | 文档列表。Query：`source_type`、`q`、`status` |
| `POST` | `/api/kb/documents/upload` | 上传 Markdown / PDF（`multipart/form-data`），保存后投递 MQ `kb.ingest` |
| `POST` | `/api/kb/web` | 抓取公开网页正文并索引快照，提交 `{url, title?}` |
| `POST` | `/api/kb/rss` | 添加 RSS 订阅源并触发导入。Body：`{feed_url, title?}` |
| `DELETE` | `/api/kb/documents/:id` | 删除文档（级联删切片/向量/卡片） |
| `POST` | `/api/kb/documents/:id/reindex` | 重新解析与向量化 |
| `GET` | `/api/kb/chunks/:chunk_id` | 原文定位接口：返回切片上下文、前后文与 `doc_title` / `heading_path` / `page_no` |
| `GET` | `/api/kb/conversations` | 历史对话列表 |
| `POST` | `/api/kb/conversations` | 新建对话。Body：`{title?, selected_doc_ids?:[]}` |
| `GET` | `/api/kb/conversations/:id/messages` | 获取某会话全部消息（含 citations 与 review_result） |
| `POST` | `/api/kb/conversations/:id/share` | 生成分享 token 并返回局域网/本地只读链接 |
| `POST` | `/api/kb/messages/:id/save-note` | 将 AI 回答“存为笔记”（写入知识库 Markdown 文档或标记 `is_saved_note=true`） |
| `POST` | `/api/kb/messages/:id/feedback` | 点赞/点踩。Body：`{feedback: "up"|"down"|""}` |
| `POST` | `/api/kb/messages/:id/review-action` | 右侧评审卡片人工确认。Body：`{action: "approve"|"needs_edit"}` |
| `GET` | `/api/kb/stats` | 本次会话统计 + 相关推荐词/文档 |
| `POST` | `/api/kb/chat/stream` | **SSE 流式智能问答**（详见第 9 节） |

---

## 6. 页面三：热点周报（Weekly Reports）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/reports` | 往期周报列表（`issue_key`, `issue_no`, `period_start`, `period_end`, `status`） |
| `GET` | `/api/reports/latest` | 最新一期完整周报数据（含 AI 摘要、metrics、trending_repos、ai_news、ai_opinions、keyword_trends、recommendations） |
| `GET` | `/api/reports/:issue_key` | 按期号查看周报（如 `2026-W52`） |
| `POST` | `/api/reports/generate` | 手动触发生成本周周报（投递 MQ `report.weekly`） |
| `POST` | `/api/reports/recommendations/bookmark` | 推荐项一键收藏进收藏夹（Body：`{title, url, purpose?, tags?}`） |

---

## 7. 页面四：PR 监控（PR Monitor）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/prs` | PR 列表。Query：`filter`（`pr_filter`）、`q`、`sort=updated_at` |
| `GET` | `/api/prs/overview` | 概览卡片（全部 / 待处理 / 已合并 / CI 通过率）、CI 分布、需要你的反馈列表、本周 PR 活动趋势 |
| `POST` | `/api/prs/sync` | 手动同步 GitHub PR（投递 MQ `pr.sync`） |
| `POST` | `/api/prs/:id/ack` | 标记某条反馈已阅（清除 `has_new_feedback` 红点） |

---

## 8. 页面五：复习（Review Cards）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/reviews/sources` | 左侧复习来源列表（按知识库文档聚合卡片数与状态） |
| `GET` | `/api/reviews/queue` | 今日待复习队列。Query：`doc_id`（可选）、`filter`（`all/due/learning/mastered`） |
| `POST` | `/api/reviews/:id/rate` | 三档评分。Body：`{rating: "forgot"|"vague"|"remembered"}`，返回更新后的 `next_review_at`、`interval_days`、`mastery_state` |
| `PATCH` | `/api/reviews/:id` | 编辑卡片问答内容 / 标记已掌握 |
| `GET` | `/api/reviews/stats` | 记忆掌握分布环图（`mastered/learning/fading/new`）、遗忘曲线点位、最近复习记录、今日进度 |

---

## 9. SSE 流式契约（`POST /api/kb/chat/stream`）

**Request Body**：
```json
{
  "conversation_id": "uuid",
  "question": "RAG 的评估指标主要有哪些？",
  "selected_doc_ids": []
}
```

**Response**：`Content-Type: text/event-stream`，按顺序推送以下事件：

```text
event: citations
data: {"message_id":"uuid","citations":[{"num":1,"chunk_id":"uuid","doc_id":"uuid","doc_title":"RAG评估.md","heading_path":"第 3.2 节","page_no":null,"snippet":"检索质量是...","score":0.87}]}

event: delta
data: {"text":"RAG 的评估通常分为三层："}

event: delta
data: {"text":"检索质量 [1]、生成质量..."}

event: done
data: {"message_id":"uuid","latency_ms":1620,"review_status":"pending"}

event: error
data: {"code":50301,"msg":"模型接口超时"}
```

> 右侧评审卡片不在 SSE 内阻塞等待；流结束后由 RabbitMQ `kb.review_answer` 异步计算，完成后经 **WebSocket** 推送 `kb.review.ready`。

---

## 10. WebSocket 事件契约（`GET /api/ws`）

服务端推送统一 JSON 格式：
```json
{ "type": "event_name", "ts": "2026-12-26T15:30:00+08:00", "data": {} }
```

| `type` | 触发时机 | `data` 示例 |
| --- | --- | --- |
| `sync.status` | 同步进度变化 / 任务开始或结束 | `{percent: 86, state: "syncing", active_jobs: 2}` |
| `bookmark.ready` | 收藏富化完成或失败 | `{bookmark_id: "...", status: "ready"}` |
| `kb.doc.status` | 文档解析/向量化状态变更 | `{doc_id: "...", status: "ready", chunk_count: 42}` |
| `kb.review.ready` | 回答异步评审卡片完成 | `{conversation_id: "...", message_id: "...", review_result: {...}}` |
| `review.cards.ready` | 复习卡片提交后刷新来源与队列 | `{"doc_id":"..."}` |
| `report.failed` | 周报生成最终失败，刷新期数和详情 | `{"issue_key":"2026-W52"}` |
| `report.ready` | 本周周报生成完毕 | `{issue_key: "2026-W52", status: "ready"}` |
| `pr.feedback` | 检测到新的他人评论/Review/CI 失败 | `{pr_id: "...", repo: "...", title: "...", reason: "changes_requested"}` |
| `review.due` | 打开工作台补偿检测到今日待复习 | `{due_count: 18}` |
