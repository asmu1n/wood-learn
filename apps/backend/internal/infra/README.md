# 基础设施与配置

[服务入口](../../cmd/server/main.go) 加载配置、初始化客户端、构造仓储与应用服务，再注册路由和启动 worker。基础设施包封装数据库连接与外部协议。业务用例、模型提示词和领域数据操作分别由应用层及领域仓储维护。

## 配置加载

默认读取 [config.yml](../../config.yml)，可通过 `-config` 指定完整配置文件。Viper 只为 YAML 中显式写成 `${变量名}` 的字段读取对应环境变量。进程环境优先于配置文件同目录的 `.env`，显式设置为空也会覆盖 `.env`。环境变量和文件配置的读取见 [配置加载代码](../config/load.go)，凭证键见 [环境变量模板](../../.env.example)。

默认 HTTP 监听 `127.0.0.1:8080`。如需由运行环境指定，可将 `http.address` 写成 `"${HTTP_ADDR}"`。

## 基础设施依赖

| 包 | 配置与默认值 | 用途 |
| --- | --- | --- |
| [database](database/) | `database.dsn` 引用 `POSTGRES_DSN` | pgx 连接 PostgreSQL 18，启动时启用 `vector` 扩展并由 Ent 初始化 schema。Ent 和 Genkit 的 PostgreSQL 插件共享 pgx 连接池。账号需要建表、迁移和读写权限。托管实例可由管理员预先启用扩展 |
| [llm](llm/) | `llm.provider`、`base_url`、`model`、`timeout` 和 `api_key`。默认硅基流动、`deepseek-ai/DeepSeek-V4.1-Flash`，出题和复盘各 90s | 启动需要 `SILICONFLOW_API_KEY`。初始化 Genkit 的 OpenAI 兼容插件与默认模型，提示词由 [测验工作流](../app/quiz/workflow/) 提供 |
| [wechat](wechat/) | `wechat.app_id`、`app_secret`、`code_to_session_url`、`timeout` 和 `session_ttl`。默认请求超时 10s，令牌有效期 720h | 启动需要 `WECHAT_APP_SECRET`。客户端负责调用微信 `code2Session`，会话签发由 [用户应用服务](../app/user/README.md) 负责 |
| [websearch](websearch/) | `tavily.base_url`、`api_key`、`timeout`，默认检索预算 8s | 通过 Tavily 搜索和提取公开网页。服务端按本次出题请求决定是否调用 |
| [embedding](embedding/) | `rag.timeout` 和 `rag.embedding.*`。默认百炼 `text-embedding-v4`、1024 维，单次索引任务和语义检索各有默认 60s 预算 | Embedding 密钥默认从 `DASHSCOPE_API_KEY` 读取密钥。[百炼 Embedding 客户端](embedding/dashscope.go) 负责向量化，向量由 [知识库 pgvector 适配](../app/knowledge/rag.go) 写入 PostgreSQL |
| [imagegen](imagegen/) | `images.endpoint`、`api_key`、`model`、`size`、`timeout`、`download_hosts`。默认 `qwen-image-3.0`、1024×1024、配图预算 60s | 按出题请求生成配图。[DashScopeImageGenerator](imagegen/dashscope.go) 仅从配置允许的域名拉取模型返回的图片。应用层使用 `images.concurrency` 和 `images.daily_limit` 控制并发与每日额度，默认分别为 3 和 20 |
| [objectstore](objectstore/) | `r2.bucket`、`r2.account_id` 或 `r2.endpoint`、`key_prefix`、`timeout`。凭证由 `APP_R2_ACCESS_KEY_ID` 和 `APP_R2_SECRET_ACCESS_KEY` 提供 | 私有 R2 客户端保存和读取测验配图。`key_prefix` 作用于新上传对象，读取使用数据库里保存的完整对象键 |
| [document](document/) | `knowledge.pdf_command` 默认 `pdftotext`。`knowledge.parse_timeout` 默认 15s | PDF 解析需要本机可执行的 Poppler 工具。TXT、Markdown 和 DOCX 由 Go 进程解析，解析超时由 [文档 worker](../app/knowledge/worker.go) 控制 |

配置加载统一检查必填参数和凭证。校验通过后，启动入口装配全部客户端。旧配置需移除 `tavily.enabled` 和 `images.enabled`。百炼生图和 Embedding 默认共用 `DASHSCOPE_API_KEY`，凭证需要具备两项权限。供应商请求在业务执行时发出，临时调用失败沿用相应的任务降级行为。

如需从此前的 COS 配置切换，将本地配置里的 `images.cos_bucket_url` 换成 `r2` 配置。需要保留的对象应按原始对象键和 `Content-Type` 复制到目标 R2 桶。数据库中的对象键可继续用于读取。

## 数据库事务

[事务接口](../port/tx.go) 供应用层使用，[实现](database/tx.go) 将当前 Ent Client 绑定到回调的 context。共享同一个管理器的仓储用 `Cli(ctx)` 沿用事务。加行锁和历史快照分别通过 `WriteClient(ctx)` 和 `SnapshotClient(ctx)` 校验当前事务模式。应用层决定何时开启事务和加锁。仓储通过传入的 context 执行数据库操作。

| 模式或回调 | 行为 |
| --- | --- |
| `WriteTx` | `READ COMMITTED` 写事务。PostgreSQL 报告死锁或序列化失败时，管理器最多尝试三次，每次重新运行最外层回调 |
| `ReadSnapshot` | 只读 `REPEATABLE READ`，供历史分页查询总数和列表 |
| `WriteTxOnce` | `READ COMMITTED` 写事务，尝试一次 |
| `AfterCommit` | 最外层成功提交后按登记顺序同步执行，事务外立即执行。回调使用进入事务前的 context |

嵌套调用共享外层事务，内层失败会标记整笔事务只能回滚。事务 context 在回调内顺序使用。模型、向量化和对象存储请求由各应用用例在对应数据库事务之外执行。

Ent 创建物理表 `document_chunk_vectors`，Genkit 插件通过共享连接池读写该表。旧开发库中已经就绪但缺少发布 runID 的文档会从原文重新构建索引。服务不再创建检索视图，也不主动删除已有旧表或视图。详见[知识库索引生命周期](../app/knowledge/README.md)。

### 业务行锁

这些流程在 `WriteTx` 回调内通过 `SELECT FOR UPDATE` 先取得行锁，再检查条件和写入。仓储通过 `WriteClient(ctx)` 要求调用方已经开启写事务。锁在事务提交或回滚时释放。

| 锁定的记录 | 使用场景 | 持锁期间执行的操作 |
| --- | --- | --- |
| 用户行 | [上传文档](../app/knowledge/service.go) | 统计该用户的文档数，确认有名额后写入待解析文档 |
| 用户行 | [预留配图额度](../app/quiz/image_quota.go) | 按任务查已有授权，汇总该用户 UTC 当日用量，再写入本次授权。重跑同一任务时复用已有授权 |
| 文档行 | [基于文档创建测验](../app/quiz/service.go) | 锁定当前用户的目标文档，检查状态为 `ready`，再写入待处理任务 |
| 文档行 | [删除文档](../app/knowledge/service.go) | 锁定同一篇文档，确认没有待处理或运行中的测验引用它，再删除 |

同一用户的上传与配图预留共用用户行锁，可能相互等待。测验创建和文档删除通过目标文档行协调。创建先提交时，删除看到活跃任务并返回 `409`。删除先提交时，创建找不到文档并返回 `404`。文件传输、文档解析、出题和生图均在对应的持锁事务之外。
