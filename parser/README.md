# parser/（Python 文档解析 sidecar）

> **当前状态**：占位目录，迁入 Mac 后随 Docker Compose 一起实现和启动。

## 职责
- 接收 Go 后端传来的 PDF / 文档文件
- 使用 `PyMuPDF` 或 `MarkItDown` 转为干净的 Markdown（尽量保留标题层级、页码锚点与表格）
- 暴露极简 HTTP 接口：`POST /parse` 返回 `{ "markdown": "...", "pages": [...], "meta": {...} }`
