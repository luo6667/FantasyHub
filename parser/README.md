# 复习资料 PDF 解析

`podman compose --env-file .env -f deploy/compose.yaml up -d --build parser` 会构建并启动解析服务。默认只对本机开放 8001 端口。

`POST /parse` 接收 `Content-Type: application/pdf` 的 PDF 原始内容，返回带页码的文本片段。支持带文字层的 PDF，扫描件可以先通过 OCR 生成文字层。
