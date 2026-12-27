# 交给 Mac 上的 GPT 执行 · FantasyHub 部署

请在这台 Mac 上部署并验证 FantasyHub。使用 Podman Desktop 的 Podman Machine 和 `podman compose` 启动 PostgreSQL 16 + pgvector、Redis 7 和 RabbitMQ。Go、Vite 和 Ollama 运行在 macOS 上。以下命令从仓库根目录 `FantasyHub` 执行，除非步骤里另有说明。

先确认当前工作区包含 `deploy/compose.yaml`、`deploy/postgres/init.sql` 和更新后的 `.env.example`。检查已有 `.env`、容器、数据卷及端口占用。复用现有配置和数据，遇到缺失的 API 密钥或数据库备份时向用户索取。数据库恢复前请确认目标库和备份来源，输出中隐去凭据。

## 1. 准备配置

确认 Podman Desktop 已运行。用 `podman machine list` 查看虚拟机，已有但停止时用 `podman machine start <名称>`，缺少虚拟机时通过 Podman Desktop 的 Settings → Resources 创建。用 `podman info` 确认引擎可连通，再用 `podman compose version` 检查 Compose。若缺少 Compose provider，从 Podman Desktop 的 Settings → Resources 中的 Compose 卡片安装。该 provider 的名称可能显示为 `docker-compose`，通过 `podman compose` 调用时使用 Podman 引擎。[Podman Desktop Compose 设置](https://podman-desktop.io/docs/compose/setting-up-compose)

检查并准备 Go（见 `server/go.mod`）、Node.js 22.12+、pnpm 和 Ollama。

```sh
test -f .env || cp .env.example .env
```

打开根目录的 `.env`，填写兼容 OpenAI 的聊天服务配置 `AI_CHAT_BASE_URL`、`AI_CHAT_API_KEY` 和 `AI_CHAT_MODEL`。`GITHUB_TOKEN` 和 SMTP 按需填写。首次启动容器前可更换示例密码。改 RabbitMQ 用户名、密码或 AMQP 端口时，同步更新 `RABBITMQ_URL`，用户名和密码有 URL 保留字符时需进行百分号编码。改 `REDIS_PORT` 时同步更新 `REDIS_ADDR`。

| 服务 | Mac 上的默认地址 | 登录信息 |
| --- | --- | --- |
| PostgreSQL | `127.0.0.1:5432` | `DB_USER`、`DB_PASSWORD`、`DB_NAME` |
| Redis | `127.0.0.1:6379` | `REDIS_PASSWORD` 可选 |
| RabbitMQ AMQP | `127.0.0.1:5672` | `RABBITMQ_URL` |
| RabbitMQ 管理界面 | `http://localhost:15672` | `RABBITMQ_USER`、`RABBITMQ_PASSWORD` |

## 2. 启动容器并初始化数据库

```sh
podman compose --env-file .env -f deploy/compose.yaml config --quiet
podman compose --env-file .env -f deploy/compose.yaml up -d
podman compose --env-file .env -f deploy/compose.yaml ps
```

PostgreSQL 首次启动时，会在空数据卷中按 `DB_NAME` 创建数据库，并自动执行 `deploy/postgres/init.sql`，启用 `vector`、`pg_trgm`、`pgcrypto` 扩展并创建业务表。可以在容器内直接查看扩展和表，无需在 Mac 上另装 `psql`。[PostgreSQL 官方镜像初始化说明](https://hub.docker.com/_/postgres)

```sh
podman compose --env-file .env -f deploy/compose.yaml exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\dx" -c "\dt"'
```

初始化 SQL 与 [数据库结构文档](../docs/02-database-schema.md) 同步，适用于新库。已有数据卷不会重跑初始化脚本，后续表结构变更应执行独立迁移。修改 `.env` 中 PostgreSQL 或 RabbitMQ 的初始化账号密码也不会改写现有数据卷中的账号。

如 Windows 上已有业务数据，用 `pg_dump` 和 `pg_restore` 迁移到一个独立的空目标库，避免和自动建好的表冲突。核对恢复结果后再将后端的 `DB_NAME` 指向恢复库。已有上传文件还要一并复制，并核对数据库中记录的绝对路径。

## 3. 启动 Ollama、后端和前端

启动 Mac 上的 Ollama 应用或在单独终端执行 `ollama serve`。然后拉取默认向量模型。

```sh
ollama pull bge-m3
```

新开终端，从仓库根目录执行以下命令。后端读取根目录的 `.env`，并在 `server/data/uploads` 保存上传文件。

```sh
cd server
go run ./cmd/server -check-config
go run ./cmd/server -workers
```

新开另一个终端，从仓库根目录启动前端。首次配置时创建 `web/.env.local`。如果该文件已存在，在文件中将 `VITE_USE_MOCK` 改为 `false`。

```sh
cd web
test -f .env.local || printf 'VITE_USE_MOCK=false\n' > .env.local
pnpm install --frozen-lockfile
pnpm exec vite --host localhost --port 5173 --strictPort
```

打开 `http://localhost:5173`。Vite 默认把 API 请求代理到 `127.0.0.1:8080`。可用 `curl --fail http://127.0.0.1:8080/api/health` 检查后端，再导入 Markdown 验证后台索引。PDF 导入需要另行配置提供 `POST /parse` 的服务，目前仓库的 `parser/` 是占位目录。

## 4. 查看日志和停止

```sh
podman compose --env-file .env -f deploy/compose.yaml logs --tail=100 postgres redis rabbitmq
podman compose --env-file .env -f deploy/compose.yaml down
```

`down` 会保留命名卷。仅在确定要清空本地数据时使用 `down -v`。若启动时提示端口冲突，修改根目录 `.env` 里的宿主机端口和对应连接地址，再运行 `up`。

## 验收与交接

确认三个容器均为 healthy 后再启动后端。检查 PostgreSQL 有三个扩展和 12 张业务表，确认后端健康接口和前端页面可访问。若模型凭据齐全，导入一份临时 Markdown，核对文档从 pending 变成 ready。完成后向用户汇报运行中的服务和访问地址、验证过的功能，以及仍缺少的配置。

## 独立的 MySQL 项目

如果用户需要在同一台 Mac 上运行其他项目的 MySQL，也使用 Podman Desktop。把它放在对应项目的 Compose 内，使用自己的端口和命名卷。已有数据时先核对源库版本和逻辑备份，再确定镜像标签及恢复路径。新库可考虑 `docker.io/library/mysql:8.4`。 [MySQL 官方镜像](https://hub.docker.com/_/mysql)
