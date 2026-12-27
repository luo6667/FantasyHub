# server/（GPT-Backend 专属目录）

> **并行规则**：只修改 `server/` 下文件，严禁改动 `web/`、`extension/`、`parser/`、`docs/`。

## 技术栈
- Go + Gin + Gorm + `pgvector-go`
- `CloudWeGo Eino`（RAG 编排 / 结构化输出）
- `github.com/rabbitmq/amqp091-go`（Exchange / Queue / ACK / Retry / DLQ）
- Redis（缓存 / ETag / 同步状态）
- SSE（AI 问答流）+ WebSocket（PR / 异步任务提醒）

## 必读契约
- `../docs/02-database-schema.md`
- `../docs/03-rabbitmq-topology.md`
- `../docs/04-eino-rag-pipeline.md`
- `../docs/05-api-contract.md`

## 分阶段实现建议
1. 配置加载 + 统一响应结构 `{code, data, msg}` + 错误码
2. 数据库模型与迁移（PG16 + `pgvector`，先写 repo 接口便于无 DB 单测）
3. RabbitMQ 拓扑声明 + 生产者/消费者/延迟重试/DLQ 封装
4. Eino AI 客户端（Chat + Ollama `bge-m3` Embedding + 可选 Rerank）
5. 五页 REST API + `/api/kb/chat/stream` (SSE) + `/api/ws` (WebSocket) + `/api/system/catch-up`

## 运行方式

在 `server/` 执行 `go run ./cmd/server -check-config` 可验证配置和七条 RabbitMQ 消费者注册。该命令检查后退出，无需监听端口或连接外部服务。

`go run ./cmd/server` 使用内存仓储，可在本机运行 HTTP API。任务记录保存在进程内。

初始化 PostgreSQL 表结构并准备好 Redis、RabbitMQ 和模型服务后，使用 `go run ./cmd/server -workers` 启用持久化和消费者。SMTP 可选，PDF 解析使用配置的 parser 服务。
