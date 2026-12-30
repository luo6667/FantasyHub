# Fantasy Hub

个人工作台包含收藏、热点周报、PR 监控和复习。

- **复习**支持导入 PDF 和 Markdown。后台模型从正文中提取知识点，按文档章节分组。每个知识点都可以编辑、定位原文并加入间隔复习。
- **收藏**支持自定义分类、链接抓取和标签。
- **热点周报**整理 GitHub 趋势和 AI 资讯，支持一键收藏和邮件通知。
- **PR 监控**跟踪 CI 状态和新反馈。

本地服务使用 PostgreSQL 16、Redis、RabbitMQ 和 PDF 解析容器。模型用于生成卡片和其他后台任务。部署方式见 [Podman Desktop 交接文档](deploy/README.md)。

升级会清理旧知识库、旧复习卡片和复习记录。首次启动持久化后端时会执行数据库迁移。

## 文档索引

- [00-kickoff.md](docs/00-kickoff.md)：双 GPT 并行开发分工、协作边界与直接投喂 Prompt 模板
- [01-architecture.md](docs/01-architecture.md)：整体架构、目录规范、启动补偿检测流程
- [02-database-schema.md](docs/02-database-schema.md)：PostgreSQL 16 完整表结构 DDL
- [03-rabbitmq-topology.md](docs/03-rabbitmq-topology.md)：RabbitMQ Exchange / Queue / Retry / DLQ / Prefetch 与消息体
- [05-api-contract.md](docs/05-api-contract.md)：REST API + WebSocket + 枚举契约

## 明确不做（一期）

- 自测题
- 导出 Markdown / 博客草稿
- 稍后读未读 / 已读状态
- 飞书导入（二期）
- 移动端多端同步（聚焦电脑端 + 浏览器插件）
- 多用户 / 权限系统
- 24/7 空转后台定时轮询
