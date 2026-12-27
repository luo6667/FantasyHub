# 08 · Fantasy Hub 异步任务事务发件箱改造方案

**状态：设计稿，尚未实施。** 适用于 PostgreSQL 持久化模式下的七类异步任务。本文的 SQL、接口、运行参数和测试均为实施建议。本次交付仅新增本文档。

## 1. 要达成的结果

用户上传文档时，即使 RabbitMQ 暂时离线，只要文件保存成功，且 PostgreSQL 已在同一事务中提交文档、任务和发件箱记录，接口就可以返回已受理。连接恢复后，Go Dispatcher 自动投递。用户无需重新上传。

| 需要回答的问题 | 权威记录 | 成功的含义 |
| --- | --- | --- |
| 用户的数据处于什么阶段 | 文档、收藏、消息、周报等业务表 | 对应业务结果已提交 |
| 任务执行到哪一步 | `job_runs` | `succeeded` 表示处理结果已提交 |
| 本轮消息是否交给了 RabbitMQ | 新表 `outbox_events` | `published` 表示收到有效的发布确认 |

目标是**至少一次投递、重复消费不重复提交业务结果**。发布确认丢失时允许重发。数据库事务无法覆盖文件系统、模型计费、SMTP 或 WebSocket，相关边界见第 5、6 节。

### 现有实现与改造入口

| 当前入口 | 风险 | 改造动作 |
| --- | --- | --- |
| [JobDispatcher.Enqueue](../server/internal/service/jobs.go) | 写入任务后同步发 MQ，进程锁只覆盖单实例 | 拆为事务内登记和提交后唤醒，取消业务层直发 |
| [SaveTurn](../server/internal/service/knowledge_chat.go)、[RAG.Stream](../server/internal/ai/rag.go) | 已原子保存消息与任务，发送仍依赖 SSE 结束后的调用 | 同事务追加发件箱，结束后的操作只负责唤醒 |
| [Workers.enqueueOnce](../server/internal/service/workers.go) | 父结果与子任务分两次提交，且扫描全部任务查重 | 在父结果事务中登记子任务，用数据库唯一约束防重 |
| [ReplayQueued](../server/internal/service/job_ledger.go) | 启动时无法从 queued 判断是否已发，可能重投 | 由 Dispatcher 扫描发件箱，移除启动时的双重发布入口 |
| [RabbitMQ.Publish](../server/internal/mq/rabbitmq.go) | 已有独立 Channel、mandatory、Return、Confirm 和 10 秒确认超时 | 复用，补齐错误分类、连接不可用时的启动流程与测试 |
| [consumeDelivery](../server/internal/mq/consumer.go) | 直接发布下一次重试，再单独写台账 | 将下一轮投递意图与任务轮次一起提交，提交后 ACK |

## 2. 一次任务的完整路径

```mermaid
sequenceDiagram
    participant S as HTTP 服务或父 Worker
    participant P as PostgreSQL
    participant D as Go Dispatcher
    participant Q as RabbitMQ
    participant W as 消费者
    S->>P: 同一事务写业务数据、job_runs、outbox_events
    P-->>S: COMMIT 成功
    S-->>D: 非阻塞唤醒，丢失可由扫描补偿
    D->>P: 短事务领取到期记录并提交租约
    D->>Q: mandatory 发布持久消息
    alt 收到正向确认且没有退回
        Q-->>D: Publisher Confirm
        D->>P: 按租约标识更新 published
    else 失败或结果未知
        D->>P: 按租约标识记录错误与下次投递时间
    end
    Q->>W: 投递任务，手动 ACK
    W->>P: 核验 job_id、轮次并领取执行权
    W->>W: 在数据库事务外执行耗时工作
    W->>P: 同一事务提交结果、任务终态及必要的子任务和发件箱
    P-->>W: COMMIT 成功
    W-->>Q: ACK
```

消费者可能在 Dispatcher 写回 `published` 之前收到消息。消费资格由任务台账决定。发布回写只改发件箱，不能把已完成任务改回排队中。

## 3. 七类任务逐项改造

下表中的“登记”统一指创建或复用任务，并为新任务写入第 0 轮发件箱。保留 [现有消息信封和队列](03-rabbitmq-topology.md)、路由名、预取数及业务重试预算。

| 任务与入口 | 同一事务必须完成的写入 | 去重键与重复执行处理 |
| --- | --- | --- |
| `bookmark.enrich` · [bookmarks.go](../server/internal/service/bookmarks.go) | 新增收藏或重整时设置 pending，并登记任务。保留选中文本与 force 语义 | `bookmark:<id>`。按 URL 哈希复用收藏，活动任务合并。结果写回只改富化字段，保留用户编辑 |
| `kb.ingest` · [knowledge_documents.go](../server/internal/service/knowledge_documents.go) | 上传、RSS 新增或重建索引时提交文档、必要的订阅信息与任务 | `kb_ingest:<doc_id>`。文档删除后旧任务安全结束。仅在新一轮重建时生成新 job_id |
| `review.extract` · [workers_content.go](../server/internal/service/workers_content.go) | 在保存切片、更新文档 ready、结束导入任务的事务中登记抽卡任务 | `review_extract:<doc_id>:<ingest_job_id>`。携带索引版本，过期任务跳过。按来源切片与问题去重，保留原卡评分和复习历史 |
| `kb.review_answer` · [knowledge_chat.go](../server/internal/service/knowledge_chat.go) | SaveTurn 保存问答、会话范围、待评审状态、任务及发件箱 | `kb_review:<message_id>`。继续使用回答 ID 作为 job_id。只允许 pending 转为 ready 或 failed，禁止覆盖人工评审 |
| `report.weekly` · [reports.go](../server/internal/service/reports.go)、[system.go](../server/internal/service/system.go) | 手动生成和启动补偿走同一登记入口。保留 Worker 的 beginReport 创建或更新期次逻辑 | `report:<ISO周>`。活动任务合并，补偿跳过已完成期次，显式重新生成允许创建新任务 |
| `report.notify` · [workers_reports.go](../server/internal/service/workers_reports.go) | 周报 ready、生成任务成功和邮件任务登记同时提交。关闭 SMTP 时明确跳过并记录原因 | `report_notify:<ISO周>`。同一期只自动通知一次，发送前复核 notified_at，结果未知转人工核对 |
| `pr.sync` · [prs.go](../server/internal/service/prs.go)、[workers_pr.go](../server/internal/service/workers_pr.go) | 手动同步与启动补偿统一登记。保留逐 PR 短事务，全部处理成功才提交同步任务成功 | 单账号沿用 `pr:sync`。按仓库与 PR 编号更新，只接受更晚的反馈，不复活已读红点 |

**两条子任务链是验收重点。** 文档 ready 后，即使进程立即退出，也必须能找到对应的抽卡任务。周报 ready 后同理，已通知或关闭邮件的情况除外。子任务终态失败只重试子任务，无需重新向量化或生成周报。

## 4. PostgreSQL 数据设计

以 [现有表结构](02-database-schema.md) 为基线。以下是目标结构草案。已有库须先完成第 8 节的数据核对，约束分阶段启用。

### 4.1 标识与约束

- `job_id` 标识一次逻辑任务。网络重发、业务重试均保留该 ID。
- `attempt` 从 0 开始，只有一次业务处理明确要求重试时才递增。将旧的 `payload._retry_attempt` 迁入独立字段。
- `outbox_events.id` 标识一轮投递。同轮重发复用它。AMQP `MessageId` 继续使用 job_id，可在 Header 附带 outbox_id 和 attempt。
- **采用 `UNIQUE(job_id, attempt)`。** 初版建议的一任务一行适合只登记首次发送。本方案同时登记业务重试，便于在持久化下一轮后安全 ACK 原消息。

```sql
ALTER TABLE job_runs
    ADD COLUMN current_attempt integer NOT NULL DEFAULT 0 CHECK (current_attempt >= 0),
    ADD COLUMN execution_token uuid,
    ADD COLUMN execution_until timestamptz,
    ADD COLUMN once_key text,
    ADD CONSTRAINT job_execution_pair CHECK (
        (execution_token IS NULL) = (execution_until IS NULL)
    );

CREATE UNIQUE INDEX uq_job_active
    ON job_runs (job_type, dedupe_key)
    WHERE status IN ('queued', 'running') AND dedupe_key <> '';

CREATE UNIQUE INDEX uq_job_once
    ON job_runs (job_type, once_key) WHERE once_key IS NOT NULL;

CREATE TABLE outbox_events (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id           uuid NOT NULL REFERENCES job_runs(id) ON DELETE RESTRICT,
    attempt          integer NOT NULL CHECK (attempt >= 0),
    exchange_name    text NOT NULL CHECK (exchange_name IN ('fh.tasks', 'fh.retry')),
    routing_key      text NOT NULL CHECK (routing_key <> ''),
    envelope         jsonb NOT NULL CHECK (jsonb_typeof(envelope) = 'object'),
    expiration_ms    bigint CHECK (expiration_ms > 0),
    status           text NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending','publishing','published','failed')),
    publish_failures integer NOT NULL DEFAULT 0 CHECK (publish_failures >= 0),
    next_retry_at    timestamptz NOT NULL DEFAULT now(),
    lease_token      uuid,
    lease_until      timestamptz,
    last_error       text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now(),
    published_at     timestamptz,
    UNIQUE (job_id, attempt),
    CHECK ((status = 'publishing') = (lease_token IS NOT NULL)),
    CHECK ((lease_token IS NULL) = (lease_until IS NULL)),
    CHECK ((status = 'published') = (published_at IS NOT NULL))
);

CREATE INDEX idx_outbox_due ON outbox_events (next_retry_at, created_at, id)
    WHERE status = 'pending';
CREATE INDEX idx_outbox_expired ON outbox_events (lease_until, id)
    WHERE status = 'publishing';
```

`once_key` 只给同一导入版本的抽卡、同一回答的评审和同一期自动邮件赋值，取对应去重键。它跨终态生效。其他任务置空，允许用户以后再次触发。子任务失败后显式恢复原任务并追加新轮次。保留一次性键或等价的业务凭证，避免清理历史导致重复通知。

建议为 `kb_documents` 增加可空的 `indexed_by_job_id UUID`，由索引提交事务更新。抽卡请求携带该 ID，读取来源和提交结果时都核验版本。旧文档在下次索引前保留空值，迁移中的旧任务按第 8 节处理。

### 4.2 事务登记接口

新增 `RecordTx(ctx, tx, spec) → (jobID, created, error)`。必须使用调用方传入的 `*repo.Repositories`，不在内部另开根事务。无伴随业务写入的手动触发可用 `Enqueue` 包装一次 `repos.Transact`。

1. 在事务中锁定需修改的业务行，先核验预期状态。固定锁顺序，所有相关入口一致。
2. 序列化并校验信封。按唯一约束执行 `INSERT ... ON CONFLICT DO NOTHING RETURNING id`。冲突时按 once_key 或活动键查回同一任务。若因并发完成查不到活动行，重新判定当前请求是否仍需创建。其他冲突返回错误。
3. 仅新建任务时提交对应业务状态与 Outbox。合并请求不能把已就绪记录重置为 pending。任一步失败都回滚，不返回受理成功。
4. 提交成功后非阻塞唤醒 Dispatcher。唤醒通道容量 1，多次通知可合并。数据库扫描负责恢复丢失的唤醒。

## 5. Dispatcher 如何工作

### 5.1 领取、发布与回写

建议初始值为并发 4、每次最多领取空闲槽位数、租约 60 秒、每 5 秒补偿一次。启动、连接恢复和收到唤醒时立即扫描。积压期间按空闲容量继续领取，空闲期间只扫描到期索引。该循环只在应用运行期间工作，不增加 GitHub 或模型定时请求。

```sql
WITH picked AS (
    SELECT id FROM outbox_events
    WHERE (status = 'pending' AND next_retry_at <= now())
       OR (status = 'publishing' AND lease_until <= now())
    ORDER BY created_at, id
    LIMIT $1 FOR UPDATE SKIP LOCKED
)
UPDATE outbox_events o
SET status = 'publishing', lease_token = gen_random_uuid(),
    lease_until = now() + interval '60 seconds'
FROM picked WHERE o.id = picked.id
RETURNING o.*;
```

领取事务提交后才进行网络 I/O。每次领取使用新 token。发布前核对信封的任务 ID、类型、去重键、轮次、路由与数据库一致性。沿用 `mq.NewEnvelope` 的校验规则和持久消息，禁止从用户输入直接选择 Exchange。

| 发布结果 | 处理方式 |
| --- | --- |
| 正向 Confirm 且没有 basic.return | 按 token 标记 published，设置 published_at，清空租约和上次错误 |
| basic.return，即使随后收到 ACK | 视为未路由，检查拓扑，告警并退避重试 |
| NACK、断线、Channel 关闭、确认超时 | 保留同轮 ID，回到 pending，递增 publish_failures |
| Broker 已确认但更新数据库失败 | 先重试条件回写，失去租约后停止。后续允许重复发布 |
| 确定无法解析的信封或非法路由配置 | 隔离为 failed，记录脱敏原因。仅在仍为当前待执行轮次时联动任务和业务失败，禁止覆盖运行中或已完成结果 |

成功、失败和续租都使用同一条件。以下以成功为例。

```sql
UPDATE outbox_events
SET status = 'published', published_at = now(), last_error = '',
    lease_token = NULL, lease_until = NULL
WHERE id = $1 AND status = 'publishing'
  AND lease_token = $2 AND lease_until > now();
```

影响行数为零表示已失去所有权。旧实例不得再写入。建议每 20 秒为在途操作续租，对打开 Channel、发布和确认设置总超时。停机时先停止领取，再限时等待在途回写，未完成记录由租约到期接管。

### 5.2 三种故障分别处理

| 类型 | 处理者 | 规则 |
| --- | --- | --- |
| 投递故障 | Dispatcher | 建议退避 1、2、4、8 秒直至 5 分钟上限，加随机抖动。基础设施故障持续重试并告警，不消耗业务次数 |
| 业务瞬时故障 | Worker + Outbox + RabbitMQ | 同事务将任务转回 queued、递增 current_attempt、登记下一轮信封。提交后 ACK 原消息。Dispatcher 按原 retryRoute 发至 fh.retry |
| 业务永久失败或耗尽次数 | Worker | 同事务提交失败状态和原因，提交后 Nack 且 requeue=false，沿用 DLQ。失败状态写入失败时重新入队 |

继续使用 [现有重试阶梯](03-rabbitmq-topology.md)。第 0 轮走 `fh.tasks`，后续轮次走 `fh.retry`。普通重试由队列 TTL 计时，GitHub 长限流走 `pr.sync.cooldown` 并保存消息过期毫秒数。业务延迟只计算一次，Outbox 的 next_retry_at 仅控制投递失败后的退避。首次发布接口目前拒绝非零轮次，需在 mq 包内提供经过校验的重试发布入口。

Publisher Confirm 只证明对应发布得到 Broker 确认。对长时间 published 但任务仍 queued 的记录，在超过该轮 TTL、限流等待和合理积压余量后告警。核查主队列、重试队列与 DLQ 后，按原轮次受控重放。不可仅因排队时间较长就批量重发。

## 6. 消费端幂等与外部副作用

以 PostgreSQL 为执行权依据。复用 [JobLedger](../server/internal/service/job_ledger.go) 的职责，Redis 预约可降低并发竞争，正确性由数据库约束及令牌校验保证。

1. **校验。** 验证消息类型、业务键、任务 ID 与轮次。已成功或旧轮次直接 ACK。已终态失败的同轮消息按死信策略处理。缺失台账、未来轮次或内容不一致的消息隔离告警，切换完成后取消消费端自动补建任务。
2. **领取。** 短事务条件更新 queued 或租约已过期的 running 行，写入新的 execution_token 与 execution_until。遇到有效租约时延迟重查，避免立即反复 Nack。必须保留可恢复的投递，避免将唯一的崩溃重投误当重复消息 ACK。
3. **执行。** 模型、网络、解析均在锁外执行。按现有 3 分钟处理超时设置执行租约和续租。丢失租约即取消后续工作，禁止旧执行者提交结果。
4. **提交。** 在同一短事务中校验 job_id、current_attempt、execution_token 和租约，写业务结果、必要的子任务和发件箱、父任务终态，清空执行租约。更新未命中则整体回滚。必须调整现有先由 Handler 提交、再由 Ledger 独立更新的分离流程。
5. **确认。** 事务提交后再 ACK。提交结果未知时保留重投机会，重投先查台账。WebSocket 在提交后尽力广播，通知失败由页面重新读取状态恢复。

| 边界 | 具体处理 |
| --- | --- |
| 文件上传 | 文件先以唯一名称安全落盘再登记事务。确认回滚后删除孤立文件，提交结果未知时先按文档 ID 查库。定期核对超过宽限期的无主文件 |
| SSE 问答 | SaveTurn 提交后才能发送 done。尽量在 done 后唤醒，后台扫描可能先触发评审。前端按 message_id 合并提前到达的评审，断线后可读取历史 |
| AI、Embedding | 已提交结果可复用。外部调用已完成而本地未提交时可能重复计费，记录 job_id 与调用次数 |
| SMTP | 发送前持久化发送尝试并使用稳定 Message-ID。明确被拒才自动重试。服务器可能已接收但本地未记账时记录结果未知，暂停自动重发并人工核对。Message-ID 本身不保证去重 |
| PR 增量同步 | 每次提交一条 PR 前校验执行权及反馈时间，保留用户已读状态。中途崩溃可重跑，整批成功时间仅在全部完成后更新 |

## 7. 接口行为与实施顺序

保持 [REST、SSE 与 WebSocket 契约](05-api-contract.md) 的成功响应结构。HTTP 成功表示事务已提交。MQ 暂时离线时仍返回已受理，业务记录维持 pending。数据库事务失败时返回错误。catch-up 的 triggered 只列出新登记的任务，active_jobs 从 job_runs 统计一次。投递积压应可在同步详情或日志中识别。

| 顺序 | 实施位置 | 完成条件 |
| --- | --- | --- |
| 1 | `server/internal/model`、`repo` | 增加表和索引、事务登记、按键查询、领取、续租及条件回写。内存适配器实现同一状态规则 |
| 2 | `service/jobs.go`、各业务 Service、`ai/rag.go` | 七类入口统一登记。替换 DispatchRecorded、enqueueOnce 和可能绕过登记的 RabbitReviewQueue 直发路径 |
| 3 | `service/outbox_dispatcher.go`、`mq/publisher.go`、`mq/rabbitmq.go` | 支持首次与重试消息的确认、退避和租约恢复，发布只保留一个入口 |
| 4 | `service/job_ledger.go`、`service/workers*.go`、`mq/consumer.go` | 实现执行权校验、结果与子任务原子提交、重试事务和提交后 ACK |
| 5 | `cmd/server/dependencies.go`、`main.go` | PostgreSQL 正常且其余依赖满足时，首次 MQ 连接失败也可启动 HTTP。后台重连并声明拓扑，准备好后启动单组消费者和投递器，移除 ReplayQueued |
| 6 | `handler`、`web`、文档和测试 | 更新原来期望 MQ 离线返回 503 的测试，验证前端等待、恢复和终态通知。同步数据库、拓扑与接口说明 |

默认内存模式保留本地演示行为，不承诺跨进程恢复。持久化模式数据库不可用时不得静默切换到内存。连接恢复期间避免同时使用库自动恢复和应用重复注册消费者。

## 8. 迁移、回滚与运行维护

**首次落地建议采用短暂停写切换。** 空库直接应用目标结构。已有数据时先备份，停止旧生产者及补偿任务，尽量排空队列，再停止消费者与旧发布器。记录主队列、重试队列、未确认消息和 DLQ 数量。

| 旧数据 | 迁移策略 |
| --- | --- |
| 同一业务键存在多个活动任务 | 先核对业务版本与实际执行结果，保留有效任务并记录合并关系，再创建唯一索引 |
| queued 且旧轮次为 0 | 核对是否已在 Broker。缺失或确认状态不明时以原 job_id 补建第 0 轮，允许幂等重投 |
| queued 且旧轮次大于 0 | 迁入 current_attempt，保留原重试预算。已在延迟队列的消息继续等待，禁止重新创建第 0 轮 |
| running | 确认旧进程退出后核对业务结果。已完成的补齐必要子任务，未完成的按当前轮次恢复。邮件结果未知先隔离 |
| succeeded、failed 或没有任务的 pending 业务行 | 已成功不重发。区分旧投递失败与业务失败。核实孤立记录的业务 ID、文件及参数后再补任务，禁止自动重放全部历史失败 |

迁移脚本应可重复执行，并输出逐类核对数量。新版本先启动消费端和 Dispatcher，确认积压回落后恢复请求入口。**旧版 ReplayQueued 与新 Dispatcher 不得同时运行。**

回滚时先暂停写入、发布与消费，保存发件箱快照。优先回退到能理解新台账和轮次的兼容版本。若只能回旧版本，先排空或逐条交接待发消息，把当前轮次映射回旧格式，核实后再启用旧启动补偿。保留新表及审计数据，不直接删表。

建议监控待发数、最老待发时长、过期租约数、Confirm 延迟与退回数、各任务失败率、重复消费拦截数、DLQ 深度及邮件结果未知数。日志关联 job_id、outbox_id、attempt 和错误类别，省略正文、令牌及完整信封。仅分批清理已终态任务的已发布历史，保留期限覆盖允许的最大重放窗口。

## 9. 测试与上线验收

以下为待执行的验收计划。内存单测覆盖状态机，真实 PostgreSQL 与 RabbitMQ 验证并发、事务、确认和断线行为。

| 故障注入或操作 | 必须观察到的结果 |
| --- | --- |
| 七类任务分别在写业务、写任务、写发件箱后模拟失败 | 同一事务内没有半成品。重复请求仅产生一个有效任务及一条首轮事件 |
| MQ 离线启动并上传文档，随后重启服务和恢复 MQ | 文件和任务保留，恢复后自动索引并抽卡，无需再次上传 |
| 两个 Dispatcher 并发领取，暂停其中一个直到租约过期 | 另一实例可接管，旧 token 无法写回，最终只有一次业务结果 |
| 解绑测试路由、模拟 NACK、确认超时、确认后立即杀进程 | 退回消息不标记成功，结果未知可重投，重发保留同一 job_id 与 attempt |
| 导入或周报完成后立即终止父 Worker | 父结果与子任务同时存在或同时回滚，不漏抽卡、不重复生成周报 |
| 在业务提交后、ACK 前断开消费者 | 重投直接命中已完成台账，不重复写卡片、不覆盖人工评审或已读状态 |
| GitHub 返回长限流，下一轮登记后立即崩溃 | 旧轮次不再执行，恢复后按原 cooldown 路由等待，投递失败不增加业务轮次 |
| 模型持续失败至耗尽，或 SMTP 接收后连接中断 | 前者提交失败并进入 DLQ，后者标记结果未知，禁止自动重复发送 |
| SSE 客户端断开、评审早于 done、WebSocket 重连 | 已提交的评审任务继续完成，重新读取消息可恢复正确状态 |
| 重复执行迁移并做一次回滚演练 | 任务数、轮次、子任务及邮件状态可核对，无双重投递进程 |

实施完成后运行后端 `go test -count=1 ./...`、`go vet ./...`，在支持的环境补跑 `go test -race ./...`。前端执行 `pnpm test` 和 `pnpm build`。上线前单独记录真实中间件版本、断点、恢复耗时和核对结果。仅通过 Mock 测试仍需保留真实联调这一验收项。
