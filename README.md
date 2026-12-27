# Fantasy Hub

个人知识工作台（桌面端本地版），整合五个核心页面：

1. **收藏**：链接抓取 / 浏览器插件一键收藏、用途分组（想学 / 想用 / 参考 / 面试 / 灵感 / 工具）、AI 摘要标签与今日整理
2. **知识库**：Markdown / PDF / RSS 导入、PostgreSQL + `pgvector` 混合检索、CloudWeGo Eino RAG 流式问答、引用溯源与异步评审卡片
3. **热点周报**：GitHub Trending 增量精选、AI 资讯/观点、与我相关推荐（一键收藏）、邮件通知
4. **PR 监控**：监控本人 GitHub PR（`luo6667`），只提醒新反馈，遵守 ETag / API 限流
5. **复习**：基于知识库导入内容自动抽取卡片，遗忘曲线（1/3/7 天）+ 记忆掌握环图

> **当前阶段**：仅完成项目骨架与并行开发契约文档。数据库、RabbitMQ、Redis、Docker Compose 和 Ollama 将在迁入 **Mac（24G）** 后统一配置启动。

## 最终技术栈

- **后端（`server/`）**：Go + Gin + Gorm + `pgvector-go` + `CloudWeGo Eino` + `amqp091-go`
- **前端（`web/`）**：Vue 3 + TypeScript + Vite + Tailwind CSS + Element Plus + ECharts
- **AI & RAG**：
  - Chat / 摘要 / 周报 / 评审：BYOK（OpenAI 兼容接口）
  - Embedding：本地 Ollama `bge-m3`（1024 维，兼容切换 OpenAI 协议）
  - 检索：PG `pgvector`（HNSW）+ 关键词混合检索 + RRF 融合（预留 Rerank API）
  - 流式：SSE（AI 问答）；实时提醒：WebSocket（PR / 异步任务 / 同步胶囊）
- **中间件（Mac 上 Docker Compose 启动）**：PostgreSQL 16 (`pgvector`) + Redis 7 + RabbitMQ 3 (management) + Python `parser` sidecar
- **任务触发**：启动 / 打开工作台补偿检测 + 手动触发（不做 24/7 空转定时轮询）

## 文档索引

- [00-kickoff.md](docs/00-kickoff.md)：双 GPT 并行开发分工、协作边界与直接投喂 Prompt 模板
- [01-architecture.md](docs/01-architecture.md)：整体架构、目录规范、启动补偿检测流程
- [02-database-schema.md](docs/02-database-schema.md)：PostgreSQL 16 + `pgvector` 完整表结构 DDL
- [03-rabbitmq-topology.md](docs/03-rabbitmq-topology.md)：RabbitMQ Exchange / Queue / Retry / DLQ / Prefetch 与消息体
- [04-eino-rag-pipeline.md](docs/04-eino-rag-pipeline.md)：CloudWeGo Eino 编排、混合检索 RRF、结构化输出与异步评审卡片
- [05-api-contract.md](docs/05-api-contract.md)：五页完整 REST API + SSE + WebSocket + 枚举契约

## 迁入 Mac 后的继续开发顺序

1. 克隆仓库到 Mac，复制 `.env.example` 为 `.env` 并填入 BYOK / GitHub Token / SMTP 配置
2. 在 Mac 宿主机安装并启动 **Ollama**，拉取 Embedding 模型：`ollama pull bge-m3`
3. 在 `deploy/` 编写并启动 `docker-compose.yml`（`postgres`、`redis`、`rabbitmq`、`parser`）
4. 按 `docs/02-database-schema.md` 执行数据库迁移
5. 并行启动 `server/`（Go 热重载）与 `web/`（Vite HMR）
6. 按照 `docs/00-kickoff.md` 完成联调与真实链路验收

## 明确不做（一期）

- 自测题
- 导出 Markdown / 博客草稿
- 稍后读未读 / 已读状态
- 飞书导入（二期）
- 移动端多端同步（聚焦电脑端 + 浏览器插件）
- 多用户 / 权限系统
- 24/7 空转后台定时轮询
