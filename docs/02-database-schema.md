# PostgreSQL 16 表结构

完整初始化 SQL 见 [deploy/postgres/init.sql](../deploy/postgres/init.sql)。复习使用 `review_documents`、`review_chunks`、`review_cards`、`review_logs`。旧数据库由后端首次启动时执行 [复习迁移](../server/internal/repo/review_documents.sql)。

抽卡轮次由 [轮次迁移](../server/internal/repo/review_rounds.sql) 创建。卡片删除时，外键会同时删除抽卡轮次中关联的位置。
