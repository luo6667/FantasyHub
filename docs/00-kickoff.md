# 00 · 双 GPT 并行开发开工总纲

> 本文档可直接拆发给两个 GPT 并行开发：**GPT-Backend** 只管 `server/`，**GPT-Frontend** 只管 `web/`。

## 1. 协作铁律

1. **目录隔离**：
   - **GPT-Backend** 只允许读写 `server/`（如需要查看契约，只读 `docs/`）。
   - **GPT-Frontend** 只允许读写 `web/`（如需要查看契约，只读 `docs/`）。
   - 严禁双方互改对方目录或擅自修改 `docs/05-api-contract.md`。
2. **契约优先**：
   - 所有接口返回统一包一层：`{ "code": 0, "data": ..., "msg": "ok" }`。
   - 枚举值、字段名（统一 `snake_case`）、SSE 事件名、WebSocket 事件名全部以 `docs/05-api-contract.md` 为唯一准绳。
3. **当前开发约束（Windows → Mac 过渡期）**：
   - 暂时**不启动 Docker / PostgreSQL / Redis / RabbitMQ / Ollama**，这些迁入 Mac 后再做。
   - **GPT-Backend**：先完成代码结构、接口契约、Gorm 模型、repo 接口、RabbitMQ 拓扑封装、Eino 流程编排与单元测试（Mock repo/MQ/LLM）。
   - **GPT-Frontend**：先用 `web/src/mocks/` 下与契约 100% 一致的 Mock 数据把五页 UI、交互、ECharts 图表和 SSE/WS 状态流跑通；联调时只需切换 `VITE_API_BASE_URL` 并关闭 `VITE_USE_MOCK`。
4. **明确不做（防范围蔓延）**：
   - 自测题、导出 Markdown/博客草稿、稍后读未读/已读、飞书导入（一期）、移动端多端同步、多用户权限、24/7 空转定时轮询。

---

## 2. 联调与验收顺序（迁入 Mac 后）

1. Mac 上启动 Ollama (`bge-m3`) + Docker Compose (`postgres` / `redis` / `rabbitmq` / `parser`)。
2. 合并前后端分支 → 逐接口核对字段与状态码（以 `docs/05-api-contract.md` / 后端为准）。
3. 真实链路验收清单：
   - [ ] 五页 UI 与定稿图一致：顶部导航、品牌统一 `Fantasy Hub`、右侧同步胶囊、满版奶油编辑风
   - [ ] 收藏一条网页链接，验证抓取降级 + RabbitMQ 异步生成摘要/标签/建议用途
   - [ ] 导入一份 Markdown / PDF，验证切分 + Ollama `bge-m3` 1024 维入库 + 混合检索
   - [ ] 知识库发起 RAG 问答：SSE 流式输出、引用编号 `[1][2]` 可定位原文、异步右侧评审卡片返回
   - [ ] 打开工作台触发 `POST /api/system/catch-up`，验证未生成周报自动入队并生成（含“与我相关推荐”一键收藏）
   - [ ] PR 监控拉取 `luo6667` 账号：ETag 缓存生效、只提醒新反馈、忽略本人操作
   - [ ] 复习卡片来自知识库导入内容，三档评分（1/3/7 天）后间隔与分布环图正确更新
   - [ ] WebSocket 正常推送 PR 新反馈 / 同步进度 / 异步任务完成通知
   - [ ] 邮件通知（SMTP）可成功发出周报生成通知

---

## 3. 直接投喂给 GPT-Backend 的 Prompt 模板

```text
你是 Fantasy Hub 的后端工程师，只允许修改 server/ 目录，不要修改 web/、docs/ 或其他目录。
请先完整阅读：
- docs/01-architecture.md
- docs/02-database-schema.md
- docs/03-rabbitmq-topology.md
- docs/04-eino-rag-pipeline.md
- docs/05-api-contract.md

技术栈：Go 1.23 + Gin + Gorm + PostgreSQL 16 (pgvector, 1024维) + Redis + RabbitMQ (amqp091-go) + CloudWeGo Eino + SSE + WebSocket。
约束：目前不启动 Docker 和数据库，请先完成分层代码（config/model/repo/mq/ai/service/handler/ws）、启动补偿检测（POST /api/system/catch-up）、RabbitMQ Exchange/Queue/DLQ/Retry 拓扑代码与 Eino RAG 编排代码，并为关键逻辑提供不依赖外部中间件的单元测试。
所有响应严格遵循 {code, data, msg} 与 docs/05-api-contract.md 字段定义。
```

## 4. 直接投喂给 GPT-Frontend 的 Prompt 模板

```text
你是 Fantasy Hub 的前端工程师，只允许修改 web/ 目录，不要修改 server/、docs/ 或其他目录。
请先完整阅读：
- docs/01-architecture.md
- docs/05-api-contract.md

技术栈：Vue 3 + TypeScript + Vite + Tailwind CSS + Element Plus + ECharts + Pinia + Axios。
视觉要求：严格还原五页“奶油编辑风”UI 定稿：
1. 顶部导航切换五页（收藏 / 知识库 / 热点周报 / PR监控 / 复习），不用左侧全局导航栏，页面占满宽屏；
2. 品牌统一为 Fantasy Hub（替换知识库定稿图里的旧品牌“问枢”和旧导航）；
3. 顶部导航右侧放同步状态胶囊（如：已同步 86% · 2小时前）；
4. 先在 src/styles/tokens.css 建立奶油编辑风设计变量，再实现五页视图与 ECharts 图表。
约束：先在 src/mocks/ 编写与 docs/05-api-contract.md 字段 100% 一致的 Mock 数据（含模拟 SSE 流式问答和异步评审卡片），确保无后端时也能完整体验五页交互；通过 VITE_USE_MOCK 开关控制切换真实后端。
```
