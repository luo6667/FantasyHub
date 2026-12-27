# extension/（浏览器插件）

> **职责**：Manifest V3 轻量浏览器插件，一键收藏当前网页到 Fantasy Hub。

- 点击插件图标读取当前 Tab 的 `url`、`title`、可选选中文本
- 选择用途（`learn/use/reference/interview/inspire/tool`）
- 调用本地后端 `POST http://127.0.0.1:8080/api/bookmarks`
