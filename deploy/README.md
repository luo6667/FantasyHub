# deploy/（Mac 迁入后启用）

> **当前状态**：按计划暂不创建 Docker/数据库运行配置，迁入 24G Mac 后再在这里补齐。

## 迁入 Mac 后要做的事
1. 编写 `docker-compose.yml`：
   - `postgres`: `pgvector/pgvector:pg16`（端口 `5432`）
   - `redis`: `redis:7-alpine`（端口 `6379`）
   - `rabbitmq`: `rabbitmq:3-management`（端口 `5672` / `15672`）
   - `parser`: 构建 `../parser`（端口 `8001`）
2. 编写 `init.sql`（直接取自 `../docs/02-database-schema.md`）
3. 宿主机运行 Ollama 并执行 `ollama pull bge-m3`
