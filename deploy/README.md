# 本地运行 Fantasy Hub

在 Podman Desktop 中启动 Podman Machine，从仓库根目录执行：

```sh
cp -n .env.example .env
podman compose --env-file .env -f deploy/compose.yaml up -d --build
```

复习资料保存在 PostgreSQL 16 和 `server/data/review-uploads`。首次以 `-workers` 启动时，数据库迁移会清理旧知识库、旧复习卡片、复习记录及向量扩展。继续使用已有的 PostgreSQL 数据卷。

从旧 `pgvector` 数据库升级时，先用原镜像启动数据库，让新版后端完成一次迁移，然后可切换到 Compose 默认的普通 PostgreSQL 镜像：

```sh
POSTGRES_IMAGE=docker.io/pgvector/pgvector:pg16 podman compose --env-file .env -f deploy/compose.yaml up -d postgres
```

启动一次新版后端，确认可以访问复习资料列表后停止后端。再运行默认的 Compose 启动命令并重新启动后端。

在两个终端分别启动后端和前端：

```sh
cd server
go run ./cmd/server -workers
```

```sh
cd web
pnpm install
VITE_USE_MOCK=false pnpm dev
```

打开 [Fantasy Hub](http://localhost:5173/reviews)。在复习页的「模型配置」选择 OpenAI 兼容模型，然后通过「导入资料」上传 `.md` 或 `.pdf`。模型密钥保存在登录钥匙串。也可以用 `.env` 的 `AI_CHAT_*` 配置后备模型。

PDF 解析容器默认监听本机 8001 端口，可通过 `PARSER_SERVICE_URL` 设置后端使用的地址。PDF 需要包含文字层。
