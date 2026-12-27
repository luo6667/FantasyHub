# 01 · 架构设计与目录规范

## 1. 系统整体架构

```text
[浏览器 / 浏览器插件]
   │  REST (JSON) / SSE (AI问答流) / WebSocket (提醒与同步)
   ▼
[Go Server (server/)]  ──Gin──Gorm──► [PostgreSQL 16 + pgvector (1024维)]
   │  ├── CloudWeGo Eino ──► [Ollama (bge-m3 Embedding)] / [BYOK OpenAI 兼容 Chat & Rerank]
   │  ├── Redis ──► GitHub ETag 缓存 / 同步进度 / 任务防重锁
   │  ├── RabbitMQ (amqp091-go) ──► 异步消费：收藏富化 / 文档解析向量化 / 卡片抽取 / 周报生成 / PR 同步 / 邮件推送
   │  └── HTTP ──► [Python Parser Sidecar (PDF -> Markdown)]
```

## 2. 仓库目录结构

```text
FantasyHub/
├── README.md
├── .gitignore
├── .env.example
├── Makefile
├── docs/                       # 架构、表结构、MQ、Eino、API 契约（唯一事实源）
├── server/                     # [GPT-Backend] Go 后端
│   ├── go.mod
│   ├── cmd/server/main.go
│   └── internal/
│       ├── config/             # 环境变量加载与校验
│       ├── model/              # Gorm 结构体 + 枚举常量
│       ├── repo/               # PG / pgvector 数据访问层
│       ├── mq/                 # RabbitMQ 连接、拓扑声明、Publisher、Consumer、重试/DLQ
│       ├── ai/                 # Eino 图/链封装、Embedding、Rerank、Structured Output、评审
│       ├── scraper/            # 网页正文抓取（Readability + Jina 降级）、RSS、GitHub API (ETag)
│       ├── notifier/           # SMTP 邮件发送
│       ├── ws/                 # WebSocket Hub（推送 PR/同步/任务通知）
│       ├── service/            # 业务逻辑与启动补偿检测
│       ├── handler/            # Gin HTTP / SSE / WS 处理器
│       └── middleware/         # CORS、日志、统一错误恢复
├── web/                        # [GPT-Frontend] Vue3 前端
│   └── src/
│       ├── api/                # Axios 封装、五页 API、SSE 流封装、WS 客户端
│       ├── assets/             # 静态资源
│       ├── components/         # 通用组件（顶部导航、同步胶囊、引用卡片、空态等）
│       ├── layouts/            # 统一顶部导航满屏布局
│       ├── mocks/              # 与契约一致的 Mock 数据（联调前使用）
│       ├── router/             # 五页路由
│       ├── stores/             # Pinia 状态（全局同步状态、提醒、会话）
│       ├── styles/             # Tailwind 入口 + 奶油编辑风 CSS 变量 tokens
│       ├── types/              # TS 类型定义（严格对应 API 契约）
│       └── views/              # bookmarks / knowledge / reports / prs / reviews
├── parser/                     # [Mac Docker 启用] Python FastAPI + PyMuPDF/MarkItDown
├── extension/                  # Manifest V3 一键收藏浏览器插件
└── deploy/                     # [Mac 启用] Docker Compose 与 init.sql
```

## 3. 启动 / 打开工作台补偿检测（替代 24/7 Cron）

由于项目跑在本地 Mac，不做无意义的 24/7 空转轮询。改为双触发：

1. **Go 服务启动完成后** 自动执行一次 `CatchUp()`；
2. **前端打开工作台时** 调用 `POST /api/system/catch-up`（后端用 Redis 锁防并发抖动，例如 60 秒内不重复检查）；
3. **手动按钮**：每个页面保留“立即同步 PR / 生成本周报告 / 重新解析”按钮，直接向 RabbitMQ 投递任务。

补偿检测检查 3 件事（基于 `job_runs` 表和 Redis 状态）：

| 检查项 | 触发条件 | 动作 |
| --- | --- | --- |
| PR 监控同步 | 距上次成功 `pr.sync` > `PR_SYNC_STALE_MINUTES`（默认 15 分钟） | 投递 MQ `pr.sync` |
| 热点周报生成 | 当前 `ISO Year-Week`（如 `2026-W52`）尚无 `weekly_reports` 记录且无 running 任务 | 投递 MQ `report.weekly` |
| 复习提醒 | 今日 `due_count > 0` 且今日未发过提醒 | 经 WebSocket 推 `review.due` |

## 4. 顶部同步状态胶囊计算口径

接口 `GET /api/system/sync-status` 返回统一数据，顶部右侧胶囊显示：`已同步 {percent}% · {last_synced_human}`：
- 分母：有效知识库文档数 + 有效收藏数 + PR 监控开关（若无数据默认 `100%`）
- 分子：`status = 'ready'` 的文档数 + `enrich_status = 'ready'` 的收藏数 +（若 PR 最近已同步记 1）
- `state`：`syncing`（有进行中任务）/ `synced` / `partial` / `error`
