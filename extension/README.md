# extension/（浏览器插件）

> **职责**：Manifest V3 轻量浏览器插件，一键收藏当前网页到 Fantasy Hub。

- 点击插件图标读取当前 Tab 的 `url`、`title`、可选选中文本
- 调用 `GET /api/bookmarks/groups` 读取当前分类，展示名称供用户选择
- 将所选分类的 `purpose` 随链接提交到 `POST http://127.0.0.1:8080/api/bookmarks`
