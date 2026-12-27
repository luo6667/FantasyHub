# web/（GPT-Frontend 专属目录）

> **并行规则**：只修改 `web/` 下文件，严禁改动 `server/`、`extension/`、`parser/`、`docs/`。

## 技术栈
- Vue 3 + TypeScript + Vite
- Tailwind CSS（主控奶油编辑风视觉与布局）+ Element Plus（表单/弹窗/选择器等基础交互）
- ECharts（环图、趋势折线、水平柱状图、迷你 sparkline）
- Pinia + Axios

## 视觉规范（以五页 UI 定稿图为准）
- 统一奶油编辑风，**顶部导航切换五页**，无左侧全局导航栏
- 页面占满宽屏
- 品牌统一为 **Fantasy Hub**（知识库定稿图旧品牌“问枢”和旧导航必须替换）
- 顶部导航右侧放置**同步状态胶囊**（如：`已同步 86% · 2小时前`）
- 建议在 `src/styles/tokens.css` 先定义背景、卡片、暖棕主色、边框、状态色与字体变量

## 必读契约
- `../docs/05-api-contract.md`（F2 按契约建立 `src/mocks/` 和真实后端切换开关）

## 本地运行

在 `web/` 下执行以下命令。

```sh
pnpm install
pnpm dev
```

打开 Vite 打印的本地地址。`/` 默认进入收藏，五页路径依次为
`/bookmarks`、`/knowledge`、`/reports`、`/prs` 和 `/reviews`。
收藏页支持六组用途筛选、关键词搜索、排序、AI 今日整理和收藏管理。
知识库支持文档导入、引用范围选择、流式问答、引用定位和异步评审。
热点周报支持往期切换、异步生成、热点趋势与推荐一键收藏。
PR 监控支持筛选、CI 与活动图表、手动同步和标记反馈已阅。
复习页支持按来源筛选、键盘翻卡与评分、原文定位和记忆统计。
顶栏支持全局搜索、同步状态和通知。按 Ctrl+K 或 ⌘K 可打开搜索。
工作台打开时会发起一次启动补偿检测，后续状态和提醒由一条共享 WebSocket 连接接收。

## F2 数据层

默认启用 Mock。真实后端联调时，将 `.env.example` 复制为 `.env.local`，
设置 `VITE_USE_MOCK=false`，然后重启 Vite。`VITE_API_BASE_URL` 默认为
`/api`，开发服务器会将 REST、SSE 和 WebSocket 代理到 `http://127.0.0.1:8080`。
生产部署可将同源 `/api` 转发给后端，或在构建时设置指向后端的 API 基地址。
生成真实联调用的静态产物时，在 `.env.local` 设置 `VITE_USE_MOCK=false` 后重新运行 `pnpm build`。

`src/api` 的 `request` 按操作名约束参数和返回类型。`streamChat` 提供
`citations → delta* → done` 或 `error` 事件，支持 `AbortSignal`。
`connectRealtime` 接收同一契约的 WebSocket 推送，连接成功后返回关闭函数。
Mock 数据保存在当前运行实例内，刷新页面会重新生成。收藏、文档、评审和周报等后台任务会模拟延迟并推送完成事件。

`05-api-contract.md` 只用文字描述的响应体，其细节参考数据库和 RAG 文档暂定，
包括列表元素、统计字段、上传的 `file` 字段及分享链接结构。周报周期使用数据库定义的日期，
带时间的字段使用 RFC3339。Mock 分享会在当前浏览器保存一份只读会话快照，
同一浏览器和站点地址可打开该链接。真实模式直接使用后端返回的分享地址。

`pnpm test` 验证契约、Mock 状态联动和本地 HTTP/SSE/WebSocket 传输。
`pnpm build` 依次执行 TypeScript 检查与 Vite 生产构建。
