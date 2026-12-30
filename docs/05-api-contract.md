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

长列表可传 `page`（从 1 开始）和 `page_size`（最多 100），返回 `items`、`total`、`page`、`page_size`。搜索参数 `q` 对完整结果执行匹配后再分页，空值表示不限制。复习汇总使用 `/api/reviews/queue` 配合 `order=count_desc` 或 `count_asc`，仅匹配问题并返回汇总字段。

## 2. 全局枚举

| 枚举 | 取值 | 中文映射 |
| --- | --- | --- |
| `purpose` | `learn` / `use` / `reference` / `interview` / `inspire` / `tool` | 想学 / 想用 / 参考 / 面试 / 灵感 / 工具 |
| `source_type` | `markdown` / `pdf` | Markdown / PDF |
| `review_rating` | `forgot` / `vague` / `remembered` | 忘记(1天) / 模糊记得(3天) / 记得(7天) |
| `mastery_state` | `new` / `learning` / `fading` / `mastered` | 新卡片 / 学习中 / 即将遗忘 / 已掌握 |

---

## 3. 系统 / 同步 / 启动补偿

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/system/sync-status` | 顶部右侧同步胶囊数据：`{percent, state, last_synced_at, last_synced_human, active_jobs}` |
| `POST` | `/api/system/catch-up` | 打开工作台触发启动补偿检测（本周周报未生成 / 今日复习提醒），返回 `{triggered: ["report.weekly"], due_review_count: 18}` |
| `GET` | `/api/system/search?q=` | 顶部全局搜索（聚合收藏和复习资料） |

---

## 4. 页面一：收藏（Bookmarks）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/bookmarks` | 列表查询。Query：`purpose`（可选）、`q`、`sort=updated_at`、`limit_per_group` |
| `GET` | `/api/bookmarks/groups` | 首页分类分组视图：返回 `{stats: {group_count, total, week_new}, groups: [{purpose, name, icon, count, items:[]}]}` |
| `POST` | `/api/bookmarks` | 新增收藏（网页粘贴或插件一键收藏）。Body：`{url, title?, purpose, source?, selected_text?, tags?}`；立即入库并返回，同时投递 MQ `bookmark.enrich` |
| `PATCH` | `/api/bookmarks/:id` | 修改用途 / 标题 / 标签 |
| `DELETE` | `/api/bookmarks/:id` | 删除收藏 |
| `GET` | `/api/bookmarks/tags` | 列出收藏标签和使用数量 |
| `POST` | `/api/bookmarks/tags` | 新建或改名，Body 为 `{name, previous?}` |
| `DELETE` | `/api/bookmarks/tags` | 按 Query `name` 删除标签并解除收藏关联 |
| `POST` | `/api/bookmarks/groups` | 新增分类，Body 为 `{name, icon}` |
| `PATCH` | `/api/bookmarks/groups/:purpose` | 修改分类名称和图标，Body 为 `{name, icon}` |
| `PATCH` | `/api/bookmarks/groups/order` | 更新分类排序，Body 为 `{order: [purpose, ...]}` |
| `DELETE` | `/api/bookmarks/groups/:purpose` | 删除分类。有收藏时必填 Query `target`，迁移完成后删除 |

---

## 6. 页面三：热点周报（Weekly Reports）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/reports` | 往期周报列表（`issue_key`, `issue_no`, `period_start`, `period_end`, `status`） |
| `GET` | `/api/reports/:issue_key` | 按期号查看周报（如 `2026-W52`） |
| `GET` | `/api/reports/:issue_key/streaks` | 截至选中周报连续至少两周上榜的 GitHub 项目，最多 5 条 |
| `GET` | `/api/reports/trending` | GitHub 热门项目，传入 `period=weekly\|monthly`、`page`，可选 `page_size`、`q`、`language`，周榜可传 `issue` 读取对应周报的点评 |
| `POST` | `/api/reports/generate` | 手动触发生成本周周报（投递 MQ `report.weekly`） |

热门榜单分周期缓存 6 小时，分页响应同时返回 `languages`、`has_ai`、`fetched_at` 和 `stale`。刷新失败时可以继续展示最近一次成功的结果。往期周报仍通过对应期号读取当期热门项目。

---

## 8. 页面五：复习（Review Cards）

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/api/reviews/sources` | 按资料返回手动标签及各状态的卡片数量 |
| `GET` | `/api/reviews/queue` | 兼容队列及复习汇总。接受 `doc_id`、`filter`、`q`。复习汇总传 `order=count_desc` 或 `order=count_asc` 及页码，返回复习次数、最后复习时间和资料名称 |
| `GET` | `/api/reviews/round` | 开始一轮或按游标读取一批卡片 |
| `POST` | `/api/reviews/:id/rate` | 三档评分。Body：`{rating: "forgot"|"vague"|"remembered"}`，返回更新后的 `next_review_at`、`interval_days`、`mastery_state` |
| `PATCH` | `/api/reviews/:id` | 编辑卡片问答、主题标签或掌握状态。传入 `tags: []` 可清空主题标签 |
| `GET` | `/api/reviews/stats` | 记忆掌握分布环图（`mastered/learning/fading/new`）、遗忘曲线点位、最近复习记录、今日进度 |

---

复习资料接口：

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/reviews/sources/:id` | 按 ID 读取单份资料及各状态卡片数 |
| POST | `/api/reviews/sources/upload` | 上传 multipart 字段 `file`，接受 PDF 和 Markdown，可附带多个 `categories` 字段 |
| PATCH | `/api/reviews/sources/:id/categories` | 设置资料手动标签，`categories: []` 清空 |
| DELETE | `/api/reviews/sources/:id` | 删除资料、原文片段、卡片和复习记录 |
| POST | `/api/reviews/sources/:id/retry` | 重试生成失败的资料 |
| GET | `/api/reviews/sources/:id/points` | 按原文顺序返回该资料的问答卡片 |
| GET | `/api/reviews/sources/:id/original` | 打开原文件 |
| GET | `/api/reviews/excerpts/:id` | 获取原文片段和 PDF 页码 |

复习资料分页接受 `filter`、重复的 `categories[]`、`q` 和 `focus`。搜索匹配资料标题或符合当前状态条件的卡片。

`/api/reviews/round` 首次请求可传 `doc_id`、`filter`、`categories[]`、`q` 和 `order`（`normal` 或 `random`）。返回 `round_id`、最多 16 条 `items`（带 `position` 和 `source_title`）、本轮剩余数 `total`、当前条件下全部来源的卡片数 `available`、已完成数 `completed` 和前后批次标记 `before`、`after`。续取使用 `round_id`、当前边界卡片的 `position` 作为 `cursor`，以及 `direction`（`next` 或 `previous`）。游标取边界之外，`cursor=0` 可从头或从尾读取。评分或标记掌握时可传 `round_id`，服务端会同时消费本轮卡片。对已消费卡片再次评分返回 HTTP 409。

支持的资料标签为 `frontend`、`backend`、`database`、`ai_agent`、`engineering`、`other`。

`DELETE /api/reviews/:id` 删除单张卡片及其复习记录。今日复习张数按本地日期内评分过的不同卡片统计。

生成状态为 `pending`、`parsing`、`ready`、`failed`。WebSocket 事件 `review.source.status` 携带 `doc_id`，前端收到后重新读取资料状态。


## 10. WebSocket 事件契约（`GET /api/ws`）

服务端推送统一 JSON 格式：
```json
{ "type": "event_name", "ts": "2026-12-26T15:30:00+08:00", "data": {} }
```

| `type` | 触发时机 | `data` 示例 |
| --- | --- | --- |
| `sync.status` | 同步进度变化 / 任务开始或结束 | `{percent: 86, state: "syncing", active_jobs: 2}` |
| `bookmark.ready` | 收藏富化完成或失败 | `{bookmark_id: "...", status: "ready"}` |
| `report.failed` | 周报生成最终失败，刷新期数和详情 | `{"issue_key":"2026-W52"}` |
| `report.ready` | 本周周报生成完毕 | `{issue_key: "2026-W52", status: "ready"}` |
| `review.due` | 打开工作台补偿检测到今日待复习 | `{due_count: 18}` |
