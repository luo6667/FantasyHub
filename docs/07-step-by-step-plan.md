# 07 · 前后端分步执行与验收清单

> 用法：每次只把 **一个步骤** 丢给对应 GPT 完成，验收通过后再发下一步。前后端可以按 B1↔F1、B2↔F2 并行推进。  
> **当前阶段（迁入 Mac 前）**：所有步骤均要求 **不依赖运行中的 Docker / DB / RabbitMQ / Ollama**，后端用接口 Mock + 单元测试验收，前端用 `VITE_USE_MOCK=true` + 浏览器界面验收。

---

## 一、后端分步清单（`GPT-Backend` · 只改 `server/`）

### B1 · 工程骨架 + 配置 + 统一响应 + 健康检查
- **目标**：初始化依赖声明、环境变量加载（`.env.example` 字段全覆盖）、Gin 启动入口、CORS、Logger/Recovery 中间件、统一响应 `{code, data, msg}`、错误码常量、`GET /api/health`。
- **验收**：`go test ./...` 通过；启动后 `GET /api/health` 返回 `{code:0, data:{status:"ok"}, msg:"ok"}`。

### B2 · 领域模型 + 枚举校验 + Gorm Schema 对齐
- **目标**：按 `docs/02-database-schema.md` 定义全部 Gorm 模型、枚举常量（`purpose` / `doc_status` / `source_type` / `review_rating` / `mastery_state` / `pr_filter`）和 `repo` 层接口（先定义 interface + 内存 Mock 实现，方便无 DB 测试）。
- **验收**：模型字段/约束与 DDL 一一对应；枚举校验单测通过；无需启动 PG 即可编译测试。

### B3 · 核心纯逻辑模块（零外部依赖，最先跑通单测）
- **目标**：实现并测通以下纯逻辑：
  1. 遗忘曲线调度（`forgot→1天`、`vague→3天`、`remembered→7天` + `mastery_state` 转换 + 记忆保持率估算）
  2. RRF 混合检索融合算法
  3. 引用编号硬校验（正则提取 `[n]`，核对召回切片边界，计算 `citation_verified/total`）
  4. PR 新反馈判定（严格忽略本人 `luo6667` 操作）
  5. 启动补偿检测决策逻辑（PR 超 15 分钟 / 本周 ISO 周报缺失 / 今日待复习 > 0）
  6. 顶部同步胶囊百分比与文案计算
- **验收**：以上 6 组核心算法单元测试全部 PASS。

### B4 · RabbitMQ 拓扑与异步框架（`internal/mq`）
- **目标**：基于 `amqp091-go` 实现 `fh.tasks` / `fh.retry` / `fh.dlx` 与 7 条业务队列 + `q.dlq.tasks` 拓扑声明、统一消息信封、手动 ACK、延迟重试、DLQ 路由、幂等防重接口、QoS Prefetch 配置。
- **验收**：提供抽象 interface 和假 Broker 单测，验证：成功 ACK、可重试错误进入 retry 且 `attempt+1`、超限进 DLQ 并回调失败状态、重复已完成任务跳过。

### B5 · Eino AI 层与适配器（`internal/ai` + `internal/scraper` + `internal/notifier`）
- **目标**：
  1. `CloudWeGo Eino` 客户端封装（BYOK OpenAI 兼容 Chat + Ollama `bge-m3` 1024 维 Embedding + 可选 Rerank）
  2. Markdown 标题感知切分器（保留 `heading_path` / `page_no` / overlap）
  3. RAG 问答编排图（输出 `citations` → `delta` 流 → `done`）
  4. 4 类 Structured Output（收藏富化、今日整理、复习卡片抽取、周报摘要点评与推荐）+ 异步 LLM-as-a-Judge 评审
  5. 网页抓取器（超时/反爬自动降级不阻塞）、GitHub API 客户端（Token + ETag）、SMTP 邮件器
- **验收**：切分器与 Prompt/JSON 解析单测通过；抓取失败正确降级为 `degraded` 且保留 URL/标题。

### B6 · 系统接口 + WebSocket Hub + 收藏 API
- **目标**：实现 `GET /api/system/sync-status`、`POST /api/system/catch-up`、`GET /api/system/search`、`GET /api/ws`（WebSocket Hub + 广播方法）、以及 **收藏页全部 API**（含 6 分组、搜索、新增投递 MQ、编辑、删除、re-enrich、AI 今日整理）。
- **验收**：用 Mock Repo/MQ 跑通 handler 集成测试，字段与 `docs/05-api-contract.md` 100% 一致。

### B7 · 知识库 API + SSE 流式问答 + 异步评审
- **目标**：实现 **知识库全部 API**（上传 MD/PDF、RSS、列表/删除/重索引、切片原文定位、会话 CRUD、分享、存为笔记、点赞点踩、评审人工确认、统计与推荐）及 `POST /api/kb/chat/stream`（严格按 `citations → delta* → done` 推送 SSE，结束后异步投递 `kb.review_answer`）。
- **验收**：用 `httptest` 验证 SSE 响应头为 `text/event-stream`、事件顺序与 JSON 格式完全正确。

### B8 · 热点周报 API + PR 监控 API + 复习 API + 消费者装配
- **目标**：补齐其余三页全部 REST API，将 B4 的 7 个 MQ Consumer 注册到 `cmd/server/main.go`（支持无外部服务时的优雅配置检查）。
- **验收**：`go build ./cmd/server` 成功，`go test ./...` 全部通过，逐条核对 `docs/05-api-contract.md` 无遗漏接口。

---

## 二、前端分步清单（`GPT-Frontend` · 只改 `web/`）

### F1 · 工程初始化 + 奶油编辑风 Design Tokens + 公共布局
- **目标**：初始化 `Vue 3 + TS + Vite + Tailwind CSS + Element Plus + ECharts + Pinia + Axios`；在 `src/styles/tokens.css` 定义奶油编辑风配色/字体/圆角/边框变量；搭建满屏顶部导航布局（**无左侧全局栏**，统一品牌 **Fantasy Hub**，五页切换 + 全局搜索框 + 右侧同步状态胶囊）。
- **验收**：`pnpm dev` 能打开框架页，顶部导航 5 页路由可切换，视觉风格贴近定稿图，宽屏占满无留白浪费。

### F2 · TS 契约类型 + Axios 封装 + Mock 开关 + WS/SSE 工具
- **目标**：按 `docs/05-api-contract.md` 建立 `src/types/`、`src/api/`（统一解包 `{code,data,msg}`）、`VITE_USE_MOCK` 开关、`src/mocks/` 逼真 Mock 数据生成器、SSE 流式消费封装、WebSocket 客户端（Mock 模式下可模拟推送提醒）。
- **验收**：所有 API 方法有严格 TS 类型；`vue-tsc --noEmit` 0 报错。

### F3 · 页面一：收藏页（`views/bookmarks`）
- **目标**：还原定稿图：顶部统计指标、用途筛选胶囊（全部/想学/想用/参考/面试/灵感/工具）、搜索与最近更新排序、“AI 今日整理”横幅、**六大用途分组卡片**（含每组 AI 摘要）、粘贴链接新增收藏弹窗、编辑/删除/重新生成摘要交互。
- **验收**：新增一条链接立刻出现在对应用途卡片，支持按用途和关键词实时筛选，无“未读/已读”多余功能。

### F4 · 页面二：知识库页（`views/knowledge`）
- **目标**：还原定稿图（**品牌统一 Fantasy Hub，替换旧“问枢”和旧导航**）：左栏文档来源列表（MD/PDF/RSS 导入弹窗、状态标签、筛选勾选范围）；中栏智能问答（新建对话、历史记录、分享、存为笔记、**模拟 SSE 流式吐字**、带 `[1][2]` 引用编号和引用来源卡片点击定位原文）；右栏异步评审卡片（可信度环、引用核查、人工标记通过/需修改）+ 本次会话统计 + 相关推荐。
- **验收**：提问后能看到引用先出、回答逐字流式出现、随后评审卡片从“核查中”变为完整结果。

### F5 · 页面三：热点周报页（`views/reports`）
- **目标**：还原定稿图：期号切换、手动生成本周报告按钮、本周 AI 摘要、4 个 KPI 迷你趋势图（ECharts sparkline）、GitHub Trending 本周精选（语言筛选、Star 增量、AI 点评、趋势线）、与我相关推荐（推荐理由 + **一键收藏**）、本周关键词热度条形图、AI 观点精选、AI 资讯本周精选。
- **验收**：点击“一键收藏”状态变为已收藏且同步出现在收藏页 Mock 数据中；无“导出 Markdown/草稿”按钮。

### F6 · 页面四：PR 监控页（`views/prs`）
- **目标**：还原定稿图：4 个概览 KPI 卡、筛选 tab（全部/待评审/有反馈/CI 失败/已合并）、搜索、PR 列表（CI 检查数/新反馈徽标/分支/已阅按钮）、右栏 CI 状态环图（ECharts）、“需要你的反馈”待办列表、本周 PR 活动趋势面积图（ECharts）、手动同步按钮。
- **验收**：筛选切换与“标记已阅”即时更新徽标与计数；顶部无多余的旧文案错位。

### F7 · 页面五：复习页（`views/reviews`）
- **目标**：还原定稿图：左栏复习来源文档列表与筛选；中栏翻卡交互（空格键翻面、参考答案与引用来源定位、`1/2/3` 快捷键对应 **忘记 1天 / 模糊 3天 / 记得 7天** 三档评分、进度条、编辑卡片/标记已掌握）；右栏遗忘曲线折线图（ECharts）、记忆掌握分布环图（已掌握/学习中/即将遗忘/新卡片）、最近复习记录、今日进度。
- **验收**：键盘空格翻卡 + 按 `1/2/3` 评分后自动切下一张，环图与最近记录实时更新，无自测题。

### F8 · 全局联调准备 + 浏览器插件骨架
- **目标**：接通顶部全局搜索弹窗、打开工作台自动调用 `catch-up`、WS 提醒轻提示（Toast + 徽标）、`vue-tsc` + `vite build` 零错误；可选同步补齐 `extension/` Manifest V3 一键收藏弹窗（调 `POST /api/bookmarks`）。
- **验收**：关闭并开启 `VITE_USE_MOCK` 切换逻辑清晰；生产构建产物正常；五页在 1440px 与 1280px 宽度下无错位溢出。

---

## 三、迁入 Mac 后的联调收尾（M1 ~ M3）

- **M1**：Mac 宿主机启动 `Ollama` 并 `ollama pull bge-m3`；`deploy/` 编写并启动 `docker-compose.yml`（`postgres`、`redis`、`rabbitmq`、`parser`）+ 执行建表 DDL。
- **M2**：后端切真 PG/Redis/RabbitMQ/Ollama/BYOK，前端设 `VITE_USE_MOCK=false` 逐页联调并核对字段。
- **M3**：按 `docs/00-kickoff.md` 的 9 项真实链路验收清单逐条打勾验收。
