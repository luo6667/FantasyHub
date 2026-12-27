# 04 · CloudWeGo Eino & RAG 编排链路

## 1. 组件选型

- **编排框架**：`CloudWeGo Eino`（`github.com/cloudwego/eino` + `eino-ext/components/model/openai` / `embedding/openai`）
- **Chat 模型**：BYOK OpenAI 兼容接口（`AI_CHAT_BASE_URL` / `AI_CHAT_API_KEY` / `AI_CHAT_MODEL`）
- **Embedding 模型**：默认本地 **Ollama `bge-m3`**（`http://127.0.0.1:11434/v1`，**1024 维**，OpenAI 兼容协议）
- **Rerank（可选）**：若 `AI_RERANK_BASE_URL` 非空，召回后走 HTTP Rerank（兼容 `bge-reranker-v2-m3` / SiliconFlow / Jina 格式）；为空则直接取 RRF 融合 Top-K

## 2. 文档入库流水线（`q.kb.ingest` 消费）

```text
原始输入 (MD / PDF / RSS)
  ├── MD: 直接读取
  ├── PDF: POST {PARSER_SERVICE_URL}/parse -> Markdown + 页码标记
  └── RSS: 拉取 Feed 条目正文并转 Markdown
        │
        ▼
[1] 结构感知切分（Eino Transformer 自定义节点）
  - 按 Markdown H1~H3 标题路径切分，目标 500~700 token，overlap 80 token
  - 保留 heading_path、page_no、原文 snapshot
        │
        ▼
[2] 批量 Embedding（Ollama bge-m3, batch=16~32）
  - 输出 vector(1024)
        │
        ▼
[3] 事务写入 PostgreSQL (kb_chunks + 更新 kb_documents.status='ready')
        │
        ▼
[4] 投递 MQ `review.extract`（异步抽取复习卡片）+ WS 推送文档就绪
```

## 3. 智能问答 RAG 图（Eino Graph，SSE 流式输出）

```text
用户输入 question + selected_doc_ids[] + conversation_id
  │
  ├─► [Node 1] Query Embedding（Ollama bge-m3）
  │
  ├─► [Node 2] Hybrid Retrieve（PostgreSQL）
  │      ├── 向量召回 Top 20（pgvector <=> cosine, 可按 doc_id IN (...) 过滤）
  │      ├── 关键词召回 Top 20（pg_trgm similarity / ILIKE）
  │      └── RRF 融合：score = sum(1 / (60 + rank_i)) → 取 Top 12
  │
  ├─► [Node 3] Optional Rerank（有配置时重排 → 取 Top 6；无配置直接取 Top 6）
  │      └── 立即向 SSE 推送 `event: citations`（前端提前渲染引用来源卡片）
  │
  ├─► [Node 4] Prompt Builder（System + 最近 6 轮历史 + 带编号 `[1]..[N]` 的切片上下文）
  │      └── 硬约束：必须仅依据参考资料回答，句末标引用编号 `[1]`，未命中明确说明依据不足
  │
  └─► [Node 5] Chat Stream（Eino Stream）
         ├── 每段 token 推 SSE `event: delta`
         └── 流结束写入 `kb_messages` (review_status='pending')
               ├── 推 SSE `event: done`
               └── 投递 MQ `kb.review_answer`（异步生成右侧评审卡片）
```

## 4. 异步评审卡片（`q.kb.review_answer` 消费）

为了不拖慢首字延迟，评审卡片在回答流结束后**异步**跑两步：

1. **代码硬校验（0 成本，100% 确定性）**：
   - 正则提取回答中的所有 `[n]` 引用编号
   - 校验 `n` 是否全部落在本次召回切片 `citations` 范围内 → 计算 `citation_verified / citation_total`
2. **轻量 LLM-as-a-Judge（Structured Output JSON）**：
   - 输入：用户问题 + 回答正文 + 引用的切片原文
   - 输出严格 JSON：
     ```json
     {
       "score": 92,
       "consistency": "pass",
       "warnings": [
         { "claim": "第 2 条指标说明可补充定义来源", "severity": "info" }
       ],
       "summary": "回答紧扣引用原文，核心概念一致。"
     }
     ```
3. 更新 `kb_messages.review_status = 'ready'`，通过 WebSocket 推送 `kb.review.ready` 给前端自动刷新右侧评审卡片。

## 5. 其他 Eino 结构化输出任务（JSON Schema）

| 任务 | 输出字段 |
| --- | --- |
| 收藏富化 (`bookmark.enrich`) | `summary`, `tags[]`, `suggested_purpose` (`learn/use/reference/interview/inspire/tool`) |
| AI 今日整理 | `content` (一段简洁总结), `highlights[]` |
| 复习卡片抽取 (`review.extract`) | `cards[]: {question, answer, hint, difficulty, heading_path, tags[]}`（每篇文档控量 5~15 张） |
| 热点周报 (`report.weekly`) | `ai_summary`, `repo_comments[]`, `ai_opinions_summary`, `recommendations[]: {title, url, reason, tags[]}` |
