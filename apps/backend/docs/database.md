# Wood Learn 数据库结构

后端使用自管 PostgreSQL 和 pgvector。服务启动时启用 `vector` 扩展并用 Ent 创建或更新表。当前代码定义了 **7 张业务表、57 个字段**。本文以当前代码在空 PostgreSQL 18 数据库上生成的表为准。历史开发库可能还有旧版遗留的表或视图。[数据库初始化](../internal/infra/database/postgres.go) · [Ent 表定义](../ent/schema/) · [生成的数据库结构](../ent/migrate/schema.go)

## 表关系

```mermaid
erDiagram
    users ||--o{ user_sessions : user_id
    users ||--o{ knowledge_documents : owner_id
    users ||--o{ image_grants : owner_id
    users o|--o{ quiz_tasks : owner_id
    users o|--o{ quiz_submissions : owner_id
    knowledge_documents ||--o{ document_chunk_vectors : document_id
    quiz_tasks ||--o{ quiz_submissions : quiz_id
    quiz_tasks ||..o| image_grants : task_id
    knowledge_documents o|..o{ quiz_tasks : request_documentId
```

实线表示数据库外键，虚线表示应用通过字段值建立的关联。测验任务把文档引用放在 `request.documentId`，配图授权把任务 ID 存在自身主键 `id`。

字段表中的默认值指数据库默认值。UUID 字符串和创建时间通常由 Ent 在应用侧生成。除明确标记可空的列外，其余列均为 `NOT NULL`。`varchar` 长度、枚举取值和正整数校验来自 Ent 或应用层。`created_at`、`expires_at` 使用 `timestamptz`，任务租约时间使用 Unix 毫秒整数。

## `users` 用户

一行代表一个应用用户。微信登录用身份摘要查找或创建对应用户。[用户 schema](../ent/schema/user.go) · [登录与档案仓储](../internal/module/user/repo/user.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | 应用用户 ID，由 Ent 生成 UUID 字符串。会话、文档、测验、作答和配图授权通过它归属用户。 |
| `wechat_subject` | `varchar`，唯一 | 将微信 AppID 和 OpenID 组成的身份序列化后计算 SHA-256，保存 64 位十六进制摘要。同一小程序下的同一微信身份重复登录时复用用户。 |
| `nickname` | `varchar`，默认空字符串 | 用户设置的显示昵称。档案接口允许最多 100 个字符。 |
| `avatar_url` | `varchar`，默认空字符串 | 用户设置的头像地址，档案接口接受 HTTP 或 HTTPS URL。 |
| `created_at` | `timestamptz` | 用户首次建档的时间，由 Ent 写入。 |

用户总经验、累计答对题数、累计题数和作答次数从 `quiz_submissions` 实时汇总。平均正确率取每次作答正确率的算术平均后取整。文档额度检查时按归属统计 `knowledge_documents`。[档案聚合](../internal/module/user/repo/user.go) · [文档额度检查](../internal/app/knowledge/service.go)

## `user_sessions` 登录会话

一行对应一次已签发的登录会话，同一个用户可以有多条会话记录。[会话 schema](../ent/schema/usersession.go) · [令牌签发与认证](../internal/app/user/service.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | Bearer token 的 SHA-256 十六进制摘要。鉴权时服务对收到的 token 计算同样的摘要，通过主键定位会话。原始 token 在登录时交给客户端。 |
| `user_id` | `varchar`，外键 → `users.id` | 会话所属用户。鉴权成功后用这个 ID 查询私有资源。 |
| `expires_at` | `timestamptz` | 会话有效期截止时间。鉴权要求该值晚于当前时间。 |
| `created_at` | `timestamptz` | 会话记录创建时间，由 Ent 写入。 |

## `knowledge_documents` 知识库文档

一行对应一次上传形成的私有文档。上传完成时已经保存全部切片，随后使用本行调度索引。[文档 schema](../ent/schema/knowledgedocument.go) · [文档仓储](../internal/module/knowledge/repo/document.go) · [索引任务仓储](../internal/module/knowledge/repo/embedding_job.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | 文档 UUID 字符串，对应 API 的 `documentId`。用于轮询、出题引用、向量关联和删除。 |
| `owner_id` | `varchar`，外键 → `users.id` | 上传者 ID。用于私有权限检查、列表筛选和统计文档额度。 |
| `file_name` | `varchar` | 上传时保存的文件名，用于文档列表和测验引用来源。 |
| `file_type` | `varchar` | 新上传文件的类型为 `txt`、`md` 或 `docx`。历史记录仍可能使用 `pdf`。 |
| `size` | `bigint` | 原始文件字节数。 |
| `status` | `varchar`，默认 `pending` | 待建索引、执行中及等待重试均为 pending，发布成功后为 ready。 |
| `chunks` | `jsonb` | 上传时提取的完整有序片段，用于向量化、重试、模型重建和关键词降级。 |
| `chunk_count` | `bigint` | 片段数量，与 chunks 同时写入。 |
| `lease_until` | `bigint`，默认 0 | 当前索引租约或下次重试时间，单位为 Unix 毫秒。 |
| `error_message` | `varchar`，默认空字符串 | 最近一次索引失败的提示，领取新一轮时清除。 |
| `index_run_id` | `varchar`，默认空字符串 | 每次领取生成的 UUID。状态为 ready 时，该值标识已经发布的索引。 |
| `embedding_fingerprint` | `varchar`，默认空字符串 | 本轮索引使用的 Embedding 配置指纹。服务地址、模型名和维度变动后，worker 通过新旧指纹差异安排重建。 |
| `embedding_failures` | `bigint`，默认 `0` | 当前指纹下已记录的向量化失败次数。三次失败后结束该轮重试，成功发布或更换指纹时清零。 |
| `created_at` | `timestamptz` | 上传记录创建时间。用于文档分页排序和后台任务领取顺序。 |

用户文档列表使用 `(owner_id, created_at, id)` 索引，任务领取使用 `(status, lease_until, created_at)` 索引。

## `document_chunk_vectors` 文档片段向量

一行对应某篇文档、某次索引轮次中的一个片段。应用层通过 Genkit PostgreSQL 插件在同一张表写入和检索。[向量 schema](../ent/schema/documentembedding.go) · [RAG 实现](../internal/app/knowledge/rag.go) · [模型指纹生成](../internal/infra/embedding/dashscope.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `uuid`，主键 | 向量行自身的 UUID，常规写入时由 Genkit 生成。 |
| `document_id` | `varchar`，外键 → `knowledge_documents.id` | 所属文档。删除文档时，数据库级联删除该文档所有轮次的向量行。 |
| `owner_id` | `varchar` | 写入时从文档继承的用户 ID，供检索直接按归属过滤。该列由应用写入。 |
| `index_run_id` | `varchar` | 这行向量所属的索引轮次。出题按文档的 `index_run_id` 匹配，定位成功发布的那一轮。 |
| `fingerprint` | `varchar` | 生成该向量时的 Embedding 配置摘要。检索主题与片段向量使用相同配置，避免比较不同向量空间的坐标。 |
| `position` | `bigint` | 片段在文档中的位置，从 `0` 开始。与 `document_id` 和 `index_run_id` 组成唯一键，保证同一轮中同一位置最多一行。 |
| `content` | `text` | 该片段的原文。相似度排序后可直接返回对应文本给出题流程。 |
| `embedding` | `vector(1024)` | 片段的 1024 维向量。pgvector 使用余弦距离比较主题向量与候选片段。 |
| `metadata` | `jsonb` | Genkit 的 JSON 元数据列。插件把专用列以外的元数据存进这里，当前实现会保留插件补充的 `id` 和 `content`。 |

检索先按用户、文档、指纹和已发布轮次筛选，再按余弦距离取前 K 条。当前表上的数据库索引是主键及 `(document_id, index_run_id, position)` 唯一 B-tree 索引。`index_run_id` 表示一次业务写入轮次，向量近邻排序由 pgvector 执行。

## `quiz_tasks` 测验生成任务

一行既记录一次创建测验的异步任务，也保存在任务完成后可重复读取的题目快照。测验成功后，任务 ID 同时作为对外的 `quizId`。[测验任务 schema](../ent/schema/quiztask.go) · [测验请求与结果结构](../internal/module/quiz/model.go) · [测验任务仓储](../internal/module/quiz/repo/quiz_task.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | 测验任务的 UUID 字符串，供前端查询生成状态，也是作答关联的测验 ID。 |
| `owner_id` | `varchar`，可空，外键 → `users.id` | 创建者 ID，用于任务归属检查。用户删除时该列由外键置空。 |
| `request` | `jsonb` | 生成时的参数快照，含主题、题量、难度，以及按请求设置的 `webSearch`、`sourceUrls`、`documentId`、`generateImages`。活跃任务是否引用文档也通过其中的 `documentId` 判断。 |
| `status` | `varchar`，默认 `pending` | 生成状态，依次为待处理 `pending`、执行中 `running`、成功 `completed` 或失败 `failed`。 |
| `lease_until` | `bigint`，默认 `0` | worker 当前领取的租约截止时间。已超时的执行中任务可以重新领取，写回时校验原租约。 |
| `quiz` | `jsonb`，可空 | 成功生成的测验快照，包括标题、摘要、题目、选项、正确答案与解释，以及可选的网页来源、文档引用、降级提示和 R2 图片对象键。服务端判分使用该快照，作答前的公开 API 会过滤正确答案与解释。 |
| `error_message` | `varchar`，默认空字符串 | 生成失败时供任务查询使用的错误说明。 |
| `created_at` | `timestamptz` | 任务创建时间，供后台按创建顺序领取。 |

`(status, lease_until, created_at)` 用于查询待处理或租约已过期的任务。每道题的图片文件保存在 R2，`quiz.imageKeys` 以题目 ID 对应对象键，下载时用已保存的完整键定位图片。[配图读取](../internal/app/quiz/service.go)

## `quiz_submissions` 作答与复盘

一行对应用户的一次提交。同步判分结果先保存，worker 再生成复盘建议。回看答题详情和用户档案统计都使用这张表。[作答 schema](../ent/schema/quizsubmission.go) · [判分与复盘结构](../internal/module/quiz/submission.go) · [作答仓储](../internal/module/quiz/repo/quiz_submission.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | 本次提交的 UUID 字符串，对应 `submissionId`，用于历史详情和复盘查询。 |
| `quiz_id` | `varchar`，外键 → `quiz_tasks.id` | 对应的测验。历史详情通过它读取测验题目。 |
| `owner_id` | `varchar`，可空，外键 → `users.id` | 作答者 ID，用于权限检查、个人历史、幂等和档案统计。用户删除时该列由外键置空。 |
| `idempotency_key` | `varchar`，可空 | 本次提交的 `Idempotency-Key`。当前 API 要求提供。与 `owner_id` 组成唯一键，使同一用户重试相同提交时复用作答记录和已有经验。 |
| `experience_gained` | `bigint`，默认 `0` | 本次获得的经验值，当前计算规则为 `10 + 2 × 答对题数`。用户总经验由该字段求和。 |
| `correct_count` | `bigint`，默认 `0` | 本次答对题数。从 `score` 提取，供历史列表展示及查询汇总。 |
| `question_count` | `bigint`，默认 `0` | 本次测验总题数。从 `score` 提取，供历史展示和正确率计算。 |
| `status` | `varchar`，默认 `pending` | 异步复盘状态。判分完成后，复盘仍可处于 `pending` 或 `running`，最终为 `completed` 或 `failed`。 |
| `lease_until` | `bigint`，默认 `0` | 复盘 worker 的租约截止时间，用于超时接手和写回校验。 |
| `score` | `jsonb` | 判分快照，含答对题数、总题数和逐题结果。逐题结果保存所选项、可选的作答用时、正确选项、正误和解释。 |
| `feedback` | `jsonb`，可空 | 复盘生成成功后保存的结构化内容，包含总结 `summary` 与建议列表 `recommendations`。 |
| `error_message` | `varchar`，默认空字符串 | 复盘生成失败的说明。已保存的判分结果仍可查询。 |
| `created_at` | `timestamptz` | 作答提交时间。当前仓储按 UTC 写入，精度截断到秒，用于历史排序和复盘任务领取。 |

`(owner_id, idempotency_key)` 是唯一索引。`(owner_id, created_at, id)` 用于个人历史分页，`(status, lease_until, created_at)` 对应复盘领取。

## `image_grants` 配图额度预留

一行记录一次测验获得的配图额度。应用在同一事务中锁定用户行，按用户和日期汇总用量，再保存授权。[配图授权 schema](../ent/schema/imagegrant.go) · [额度事务](../internal/app/quiz/image_quota.go) · [额度仓储](../internal/module/quiz/repo/quiz_image_quota.go)

| 字段 | PostgreSQL 类型与约束 | 用途 |
| --- | --- | --- |
| `id` | `varchar`，主键 | 值来自测验任务 ID。主键保证每个任务最多一条授权。重跑同一任务时先读取已有授权，避免重复扣额度。 |
| `owner_id` | `varchar`，外键 → `users.id` | 使用额度的用户 ID。统计每日用量时按该字段筛选。 |
| `quota_day` | `varchar` | UTC 自然日，格式 `YYYY-MM-DD`。用于每日额度的统计分组。 |
| `granted` | `bigint` | 该任务预留的配图张数。预留按实际授权量计入用量，后续生图或存储失败时仍保留记录。 |

`(owner_id, quota_day)` 是普通索引，支持每日额度汇总。同一天可以有多条不同任务的授权记录。

## 删除关系

| 操作 | 关联数据处理 |
| --- | --- |
| 删除知识库文档 | `document_chunk_vectors.document_id` 使用 `ON DELETE CASCADE`，删除所有索引轮次。应用层先检查该文档是否被待处理或运行中的测验引用。已完成的测验保留自身的生成快照。 |
| 删除测验任务行 | `quiz_submissions.quiz_id` 使用 `NO ACTION`，存在作答时数据库会阻止删除。 |
| 删除用户行 | 测验和作答的 `owner_id` 使用 `ON DELETE SET NULL`。会话、文档和配图授权的用户外键使用 `NO ACTION`，仍有关联记录时会阻止删除用户。 |

这三条描述的是数据库外键及文档删除用例。日常业务的行锁、租约和事务边界见 [基础设施文档](../internal/infra/README.md)。
