# 06 · Fantasy Hub 产品与技术规格说明书（Spec）

> Triage label: `ready-for-agent`  
> 说明：当前仓库尚未配置远程 Issue Tracker，规格文档先落盘于 `docs/06-spec.md`。

## Problem Statement

作为一名专注 Go 与 AI Agent 方向的个人开发者，日常技术积累分散在浏览器书签、PDF/Markdown 文档、RSS 订阅、GitHub Trending、自己的 GitHub PR 通知以及零散笔记中。信息存得下但查不到、看完容易忘、PR 反馈容易混在自己的操作里被漏看、热点和个人收藏之间没有关联推荐。

## Solution

构建一个单用户、桌面端本地优先的个人知识工作台 **Fantasy Hub**，采用统一的奶油编辑风、顶部导航满屏布局，将五个高频工作流整合到同一套系统中：

1. **收藏**：一键收藏链接（网页粘贴 / 浏览器插件），按自定义分类分组，自动抓取正文并异步生成标签和建议用途。
2. **知识库**：支持导入 Markdown / PDF / RSS，建立基于 PostgreSQL + `pgvector` 与 CloudWeGo Eino 的混合检索 RAG 问答，回答流式输出、带引用编号并可定位原文，同时异步产出回答质量评审卡片。
3. **热点周报**：按周在项目内生成 GitHub Trending 增量精选、AI 资讯与观点精选，并结合收藏与技术栈（Go / AI Agent）给出“与我相关推荐”与一键收藏，支持邮件通知。
4. **PR 监控**：监控本人 GitHub 账号（`luo6667`）的 PR，只提醒他人新反馈与 CI 状态变化，遵守 GitHub API 限流与 ETag 缓存。
5. **复习**：基于知识库导入内容自动抽取问答卡片，按遗忘曲线（1 / 3 / 7 天三档评分）安排复习间隔，展示记忆掌握分布与复习记录。

## User Stories

### 全局与工作台体验
1. As a user, I want to switch between 收藏, 知识库, 热点周报, PR监控, and 复习 from a unified top navigation bar without a left sidebar, so that every page uses the full screen width consistently.
2. As a user, I want consistent Fantasy Hub branding and cream editorial styling across all five pages (replacing the legacy “问枢” branding from the knowledge base mockup), so that the workbench feels cohesive.
3. As a user, I want to see a sync status pill on the right side of the top navigation bar (e.g., `已同步 86% · 2小时前`), so that I always know whether indexing and monitoring are up to date.
4. As a user, I want global search in the top navigation bar to quickly locate bookmarks, knowledge documents, and PRs, so that I do not have to switch tabs just to find something.
5. As a user, I want opening the workbench to automatically trigger a catch-up check (PR poll if stale > 15 min, current week report if missing, daily review reminder if due), so that I get fresh data without running 24/7 cron jobs on my laptop.
6. As a user, I want real-time WebSocket notifications when a PR receives new feedback, a background ingest finishes, a weekly report is ready, or an answer review card completes, so that the UI updates without manual refreshing.

### 1. 收藏
7. As a user, I want to paste a URL to bookmark it and choose a purpose (`learn` / `use` / `reference` / `interview` / `inspire` / `tool`), so that every bookmark is organized by how I intend to use it.
8. As a user, I want to bookmark the current web page with one click using a Manifest V3 browser extension, so that saving links causes minimal friction.
9. As a user, I want bookmarking to return immediately without waiting for web scraping or AI enrichment, so that saving never feels blocked.
10. As a user, I want web scraping failures (anti-bot/timeout) to degrade gracefully to URL + title without losing the bookmark, so that my collection stays reliable.
11. As a user, I want the system to asynchronously generate a summary, tags, and a suggested purpose for each bookmark via an OpenAI-compatible chat model, so that I spend less effort organizing.
12. As a user, I want to view bookmarks grouped into six purpose cards with per-group counts, AI summaries, search filtering, and sorting by recently updated, so that I can scan my collection at a glance.
13. As a user, I want to create, rename, reorder, and delete bookmark categories and choose their icons. Deleting a populated category moves its bookmarks to a category I select.
14. As a user, I want to edit a bookmark’s title, purpose, or tags, re-run AI enrichment, or delete it, so that I can correct AI suggestions anytime.

### 2. 知识库
15. As a user, I want to import Markdown files, PDF files, and official RSS feeds into my knowledge base while preserving source links and content snapshots, so that I own my reference corpus cleanly.
16. As a user, I want imported documents to be parsed into Markdown, chunked with heading/page metadata, embedded with local Ollama `bge-m3` (1024-dim), and indexed in PostgreSQL `pgvector` asynchronously, so that large imports do not freeze the UI.
17. As a user, I want to see document indexing status (`pending` / `parsing` / `embedding` / `ready` / `failed`), re-index failed documents, and delete documents with cascading cleanup of chunks and vectors, so that the index stays clean.
18. As a user, I want to ask questions with optional filtering to specific imported documents, using hybrid search (vector similarity + keyword matching fused via RRF, plus optional rerank), so that technical terms and semantic queries both retrieve accurately.
19. As a user, I want AI answers to stream via SSE with inline citation numbers (`[1]`, `[2]`), so that I get fast feedback and can verify claims.
20. As a user, I want to click a citation card to locate the exact source snippet, heading path, and page number, so that I can verify the answer against original text.
21. As a user, I want a right-side review card computed asynchronously after streaming completes that reports deterministic citation verification, fact consistency warnings, and overall quality score, with manual approve / needs-edit actions, so that answer trustworthiness is visible without slowing down streaming.
22. As a user, I want to start a new conversation, view conversation history, generate a share link, save an AI answer as a note, give thumbs up/down feedback, and view session stats and related recommendations, so that useful research compounds over time.

### 3. 热点周报
23. As a user, I want a weekly hotspot report generated in-app (never exported) containing an AI summary, KPI metrics, GitHub Trending sorted by star delta with AI commentary, AI news highlights, AI opinion highlights, and keyword heat trends, so that I can catch up in one sitting.
24. As a user, I want to browse past weekly issues by ISO week and manually trigger generating the current week’s report, so that I control report generation on a local machine.
25. As a user, I want a “与我相关推荐” section tailored to my bookmarks and Go / AI Agent tech stack with recommendation reasons and one-click bookmarking, so that hotspots translate directly into my workflow.
26. As a user, I want optional SMTP email notification when a new weekly report is generated, so that I notice new issues even when away from the tab.

### 4. PR 监控
27. As a user, I want to monitor PRs for my GitHub account (`luo6667`) including new comments, reviews, CI/check changes, merges/closes, and maintainer requests, so that I never miss feedback.
28. As a user, I want the monitor to ignore my own actions and only alert on new external feedback, so that alerts stay high-signal.
29. As a user, I want to filter PRs by `all` / `pending_review` / `has_feedback` / `ci_failed` / `merged`, view CI pass-rate overview, see a “需要你的反馈” list, and view weekly PR activity trends, so that I can triage quickly.
30. As a user, I want GitHub API calls to use my token, Redis caching, and `ETag` / `If-None-Match` conditional requests, so that I stay well within rate limits.
31. As a user, I want to acknowledge a feedback alert to clear its unread state, so that my triage list reflects reality.

### 5. 复习
32. As a user, I want review flashcards automatically extracted from imported knowledge base documents (no manual quiz creation), so that review material stays grounded in what I imported.
33. As a user, I want to flip a card to see its reference answer and source citation link, so that I can jump back to the exact section if confused.
34. As a user, I want to rate each card as `forgot` (1 day), `vague` (3 days), or `remembered` (7 days), updating its next review date and mastery state according to a forgetting curve schedule, so that I focus effort on weaker memories.
35. As a user, I want to see a mastery distribution ring chart (`mastered` / `learning` / `fading` / `new`), forgetting curve chart, recent review history, and today’s progress, so that I stay motivated.
36. As a user, I want to edit a card’s question/answer or mark it as mastered directly, so that I can refine noisy AI-extracted cards.

## Implementation Decisions

- **Deployment & Environment Transition**: Final target is local Mac (24GB RAM) using Docker Compose for `postgres` (`pgvector:pg16`), `redis` (`7-alpine`), `rabbitmq` (`3-management`), and Python `parser` sidecar (`FastAPI + PyMuPDF/MarkItDown`), while running `Ollama` (`bge-m3`, 1024-dim), Go `server`, and Vue `web` natively on macOS. Docker/DB initialization is deferred until migrating to Mac.
- **Trigger Model (No 24/7 Cron)**: Replace always-on cron polling with startup catch-up + frontend-open `POST /api/system/catch-up` (Redis-debounced) + explicit manual trigger buttons; all background work routes through RabbitMQ.
- **Backend Architecture (`server/`)**: Go 1.23 + Gin + Gorm + `pgvector-go` + `amqp091-go` + CloudWeGo Eino. Layered by `config`, `model`, `repo`, `mq`, `ai`, `scraper`, `notifier`, `ws`, `service`, `handler`, and `middleware`.
- **Database Schema**: Detailed DDL lives in `docs/02-database-schema.md`. Key decisions include UUID primary keys, `vector(1024)` with HNSW cosine index, `pg_trgm` GIN indexes for keyword retrieval, `ON DELETE CASCADE` from `kb_documents` to `kb_chunks` and `review_cards`, `embedding_model`/`embedding_dim` tracking for safe model switching, `ease_factor` reserved for future SM-2/FSRS upgrade, and `job_runs` for catch-up deduplication.
- **Async Queue Topology**: RabbitMQ topology (`fh.tasks`, `fh.retry`, `fh.dlx`, 7 business queues + `q.dlq.tasks`) with manual ACK, bounded retries with delayed re-queueing, QoS prefetch limits, and idempotent consumers (see `docs/03-rabbitmq-topology.md`).
- **AI / RAG Pipeline**: CloudWeGo Eino orchestrates ingestion, hybrid retrieval (vector + keyword + RRF + optional rerank), SSE streaming Q&A with `[n]` citation enforcement, structured JSON outputs for bookmark enrichment / flashcards / weekly reports, and asynchronous two-stage review cards (deterministic citation check followed by LLM-as-a-Judge). Full flow in `docs/04-eino-rag-pipeline.md`.
- **Frontend Architecture (`web/`)**: Vue 3 + TypeScript + Vite + Tailwind CSS + Element Plus + ECharts + Pinia + Axios. Cream editorial design tokens defined upfront; Mock mode (`VITE_USE_MOCK`) mirrors API contract 100% so frontend completes independently before Mac integration.
- **API & Realtime Contract**: Unified `{code, data, msg}` envelope, `snake_case` fields, `RFC3339` timestamps, REST endpoints across all 5 pages, SSE event protocol (`citations`, `delta`, `done`, `error`), and WebSocket event protocol (`sync.status`, `bookmark.ready`, `kb.doc.status`, `kb.review.ready`, `report.ready`, `pr.feedback`, `review.due`). Full contract in `docs/05-api-contract.md`.
- **Browser Extension (`extension/`)**: Minimal Manifest V3 popup calling local `POST /api/bookmarks`.

## Testing Decisions

- **Testing Principle**: Test observable external behavior across high-level seams (HTTP handlers/SSE streams, service catch-up logic, MQ consumer retry/idempotency, RAG fusion/citation checking, forgetting-curve scheduling) rather than internal private helpers.
- **Key Seams to Verify**:
  1. **API Contract Seam (Backend & Frontend)**: Request/response shapes, `{code, data, msg}` envelope, enum validation, error codes, and SSE event ordering (`citations` → `delta*` → `done`).
  2. **Pure Domain Logic Seam (No DB/Docker needed now)**: RRF fusion scoring, deterministic `[n]` citation verification, forgetting-curve interval calculation (`forgot`/`vague`/`remembered` → `1`/`3`/`7` days & mastery state transitions), PR external-feedback filtering (ignoring `author == luo6667`), and startup catch-up decision rules.
  3. **Queue & Adapter Seam (Mocked interfaces)**: RabbitMQ retry/DLQ routing decisions and idempotent skipping of already-`ready` jobs; web scraper degradation when fetch fails.
  4. **End-to-End Acceptance Seam (On Mac after Docker/Ollama up)**: Real link bookmark enrichment, real Markdown/PDF ingest + `bge-m3` RAG QA + async review card, weekly report generation + one-click bookmark, `luo6667` PR ETag sync, 3-tier card rating, WS notifications, and SMTP email delivery.
- **Frontend Verification**: Type-check (`vue-tsc`), production build (`vite build`), and browser visual verification of all 5 pages in mock mode against the cream editorial mockups before integration.

## Out of Scope

- 自测题 / 练习题生成
- 导出 Markdown / 博客草稿
- 稍后读未读 / 已读状态
- 飞书文档导入（二期）
- 移动端多端同步（一期专注桌面端 + 浏览器插件）
- 多用户 / 登录认证 / 权限系统
- 24/7 空转后台定时轮询任务
- 绕过授权抓取他人知识库

## Further Notes

- Windows 过渡期不启动 Docker、PostgreSQL、Redis、RabbitMQ 或 Ollama；双方先在各自目录（`server/`、`web/`）按 `docs/07-step-by-step-plan.md` 逐步实现并自测。
- 迁入 24G Mac 后按 `README.md` 与 `docs/00-kickoff.md` 完成中间件启动与真实链路验收。
- WeChat notification is deferred; SMTP email notification is the v1 notification commitment for weekly reports.
