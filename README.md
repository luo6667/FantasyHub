# Fantasy Hub

Fantasy Hub 是一个面向开发者的个人工作台。用它整理技术链接、查看 GitHub 热门项目，并把读过的 PDF 和 Markdown 资料变成可以反复复习的卡片。

## 功能

| 模块 | 可以做什么 |
| --- | --- |
| **收藏** | 保存网页链接，自定义分类和标签，搜索已收藏的资料。后台抓取网页内容，补充标签和分类建议。 |
| **热点周报** | 切换 GitHub Trending 周榜和月榜，按语言筛选，查看新增 Stars、关键词热度和连续上榜项目。可以回看往期周报，阅读 AI 生成的编辑导读。 |
| **复习** | 导入 PDF 和 Markdown，让模型按章节提取知识点。卡片可以编辑、定位原文，并按「忘记 / 模糊 / 记得」评分，安排下一次间隔复习。 |

## 快速体验

使用 Mock 数据即可浏览三个模块。准备好 Node.js 和 pnpm，从仓库根目录执行：

```sh
cd web
pnpm install
VITE_USE_MOCK=true pnpm dev
```

打开 [http://localhost:5173](http://localhost:5173)。

## 完整运行

完整模式需要 Go 和 Podman，数据库、消息队列和 PDF 解析服务由 Compose 启动。

1. 在 Podman Desktop 启动 Podman Machine，然后从仓库根目录执行：

   ```sh
   cp -n .env.example .env
   podman compose --env-file .env -f deploy/compose.yaml up -d --build
   ```

2. 从仓库根目录，在一个终端启动后端：

   ```sh
   cd server
   go run ./cmd/server -workers
   ```

3. 从仓库根目录，在另一个终端启动前端：

   ```sh
   cd web
   pnpm install
   VITE_USE_MOCK=false pnpm dev
   ```

4. 打开 [Fantasy Hub](http://localhost:5173)。生成复习卡片和周报导读需要 OpenAI 兼容模型。在复习页的「模型配置」中添加模型，也可以通过根目录 `.env` 的 `AI_CHAT_*` 配置后备模型。

可在 `.env` 中通过 `REPORT_HTTP_PROXY` 配置 GitHub Trending 抓取代理，通过 `SMTP_*` 配置周报邮件通知。升级已有数据库时，旧版知识库、复习卡片和复习记录会在首次启动持久化后端时被清理。详情见 [本地部署与升级](deploy/README.md)。

## 项目结构

| 目录 | 用途 |
| --- | --- |
| [`web/`](web/) | Vue 3、TypeScript 和 Vite 前端，使用 Element Plus 和 ECharts。 |
| [`server/`](server/) | Go、Gin 和 Gorm 后端，提供 REST API、WebSocket 和后台任务。 |
| [`parser/`](parser/) | PDF 转 Markdown 的解析服务。 |
| [`deploy/`](deploy/) | PostgreSQL 16、Redis、RabbitMQ 和解析服务的 Compose 配置。 |

## 开发命令

| 命令 | 工作目录 | 用途 |
| --- | --- | --- |
| `go test ./...` | `server/` | 运行后端测试 |
| `pnpm test` | `web/` | 运行前端测试 |
| `pnpm build` | `web/` | 检查 TypeScript 并构建静态页面 |

[架构](docs/01-architecture.md) · [数据库](docs/02-database-schema.md) · [消息队列](docs/03-rabbitmq-topology.md) · [API 契约](docs/05-api-contract.md)
