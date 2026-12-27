# 03 · RabbitMQ 拓扑设计

使用官方 Go 库 `github.com/rabbitmq/amqp091-go`，Mac 开发期使用 `rabbitmq:3-management` 镜像（管理界面 `:15672`）。

## 1. Exchange 规划

| Exchange | 类型 | Durable | 用途 |
| --- | --- | --- | --- |
| `fh.tasks` | `direct` | `true` | 主业务异步任务分发 |
| `fh.retry` | `direct` | `true` | 延迟重试队列绑定（TTL 到期回流 `fh.tasks`） |
| `fh.dlx` | `direct` | `true` | 死信交换机（超过最大重试次数进入 DLQ） |

## 2. Queue 清单

| 队列名 | Routing Key | Prefetch (QoS) | 最大重试 | 重试延迟 | 死信队列 | 消费职责 |
| --- | --- | --- | --- | --- | --- | --- |
| `q.bookmark.enrich` | `bookmark.enrich` | `3` | 3 | 15s / 60s / 180s | `q.dlq.tasks` | 抓网页正文（含 Jina 降级）→ Eino 生成摘要/标签/建议用途 |
| `q.kb.ingest` | `kb.ingest` | `2` | 3 | 30s / 120s / 300s | `q.dlq.tasks` | 调 `parser` 转 Markdown → 结构切分 → Ollama `bge-m3` 向量化入 PG → 完成后投递 `review.extract` |
| `q.review.extract` | `review.extract` | `2` | 2 | 30s / 120s | `q.dlq.tasks` | 从已就绪文档切片抽取 Q&A 复习卡片（Structured Output） |
| `q.kb.review_answer` | `kb.review_answer` | `3` | 2 | 10s / 30s | `q.dlq.tasks` | 异步执行回答评审卡片（硬校验引用 + LLM-as-a-Judge）→ WS 推前端 |
| `q.report.weekly` | `report.weekly` | `1` | 2 | 60s / 300s | `q.dlq.tasks` | 抓 GitHub Trending / AI 资讯 → Eino 总结点评与推荐 → 写库 → 投递 `report.notify` |
| `q.report.notify` | `report.notify` | `1` | 3 | 60s / 180s / 600s | `q.dlq.tasks` | 通过 SMTP 发送本周报告生成通知邮件 |
| `q.pr.sync` | `pr.sync` | `1` | 2 | 30s / 120s | `q.dlq.tasks` | 调 GitHub API（带 token + Redis ETag）同步 `luo6667` PR → 识别新反馈 → WS 推送 |

### 统一死信与延迟重试策略
- 主队列声明 `x-dead-letter-exchange: fh.dlx`、`x-dead-letter-routing-key: dlq.tasks`。
- 消费者遇到可重试错误（如网络超时、OpenAI/GitHub 429）：
  - 若 `attempt < max_retries`：手动 `Ack` 原消息，同时向 `fh.retry` 发布 `attempt+1` 的新消息（设置消息级 `Expiration` 或对应 TTL retry queue），到期自动路由回 `fh.tasks`。
  - 若超过最大重试次数：更新数据库对应业务状态为 `failed`（写入 `error_msg`），经 WebSocket 通知前端，并 `Nack(requeue=false)` 进入 `q.dlq.tasks` 便于管理界面排查。
- **幂等性**：所有消息携带 `job_id` / `dedupe_key`，消费者开工前先检查数据库状态，避免重复执行（如已 `ready` 的文档不重复向量化）。

## 3. 统一消息信封（JSON）

```json
{
  "job_id": "uuid",
  "event_type": "kb.ingest",
  "dedupe_key": "kb_ingest:<doc_id>",
  "attempt": 0,
  "max_retries": 3,
  "created_at": "2026-12-26T15:30:00+08:00",
  "payload": {
    "doc_id": "uuid"
  }
}
```

### GitHub 限流

当 GitHub 返回的等待时间超过当前重试档位，消费者将消息发到 fh.retry 下的 pr.sync.cooldown 路由。专用队列 q.pr.sync.cooldown 使用单条消息的 expiration 等待，过期后回流 fh.tasks 的 pr.sync 路由。普通瞬时错误仍按原档位重试。
