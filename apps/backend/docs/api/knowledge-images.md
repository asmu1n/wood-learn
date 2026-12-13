# 第四批 · 私有知识库与配图

所有接口使用微信登录取得的 `Authorization: Bearer <token>`。文档、测验及配图均按当前用户检查归属。

## 私有文档

| 请求 | 成功状态 | 响应内容 |
| --- | --- | --- |
| `POST /api/knowledge/documents` | `202` | 以 `multipart/form-data` 的 `file` 字段上传，可附带 `fileName` 文本字段保留原始文件名，返回文档元数据和 `Location` |
| `GET /api/knowledge/documents?page=1&pageSize=10` | `200` | 当前用户的 `items`、`page`、`pageSize`，每页最多 50 条 |
| `GET /api/knowledge/documents/{documentId}` | `200` | `documentId`、`fileName`、`fileType`、`size`、`status`、`chunkCount` 和 `createdAt`，失败时附 `error` |
| `POST /api/knowledge/documents/{documentId}/retry` | `200` | 重启已耗尽重试次数的索引任务，返回空数据。无需重试时返回 `409`。 |
| `DELETE /api/knowledge/documents/{documentId}` | `200` | 删除自己拥有的文档，响应 `data` 为 `null` |

省略 `page` 或 `pageSize` 时分别使用 1 和 10。`page` 须为 1 至 1000000 的整数，`pageSize` 须为 1 至 50 的整数，传空值或超出范围返回 `400 / 40000`。

每次请求只保存 `file` 字段里的第一个文件。可选的 `fileName` 使用第一个文本值，其余表单字段不参与处理。

支持 UTF-8 TXT、UTF-8 Markdown 和 DOCX。文件大小上限 10 MiB，解析文本上限 512 KiB。上传 PDF 等其他格式会返回 `400 / 40000`。已有切片的历史 PDF 仍可读取和建立索引。上传完成解析切片并提交事务后返回 202、`status=pending` 和实际 `chunkCount`。无效文件直接返回 400，不占额度。建索引期间保持 pending，发布成功后变为 ready。自动重试耗尽时返回 `retryExhausted=true` 和 `error`，客户端停止轮询并可发起手动重试。

文档归属不符或不存在时返回 `404 / 40001`。将尚未就绪或处理失败的文档用于出题时返回 `409 / 40900`。超过上传大小限制时返回 `413 / 40000`。

每人默认最多保存 10 篇文档，可通过 `knowledge.max_documents_per_user` 调整。达到上限时，上传返回 `409 / 40900`。删除会清除该文档的元数据、片段与向量，并释放一个名额。文档用于排队或执行中的出题任务时，删除返回 `409 / 40900`。已完成的测验及作答仍可查询。

## 基于文档出题

```json
{
  "topic": "蓝桐账本的档案编号",
  "questionCount": 3,
  "difficulty": "easy",
  "documentId": "替换为已就绪的文档 UUID",
  "generateImages": true
}
```

在 `POST /api/quizzes/tasks` 请求中选择 `documentId`。Genkit PostgreSQL 检索器调用百炼生成主题向量，由 pgvector 在当前用户的指定文档中查找最相关的至多四段。知识库 worker 读取保存的切片，为整篇文档分批并发生成向量，整篇成功后由 Genkit 批量写入。worker 再发布本轮 runID，出题只检索已发布轮次。向量化失败时用已保存的片段整篇重试。就绪文档在运行时遇到语义检索超时或失败时，服务使用词项匹配。没有词项匹配时使用文档开头。Genkit 将选中的片段作为参考资料交给配置的模型。若同时启用联网出题，私有片段优先用于生成题目，Tavily 只接收请求中的主题或 URL。完成后，`result.knowledgeSource` 返回 `documentId`、`fileName` 和实际使用的 `chunkCount`。

删除文档和级联删除其向量记录在同一个 PostgreSQL 事务内完成。后台索引任务发现文档已删除时会结束。已有活跃测验任务引用文档时，删除仍返回 `409 / 40900`。

## 可选配图

作答页通过题目返回的 `imageUrl` 读取配图。该地址的格式为 `GET /api/quizzes/{quizId}/images/{questionId}`。

`generateImages` 省略时为 `false`。启用后，服务将已生成的题干和知识点交给百炼 `qwen-image-3.0` 生成图片，将成功结果保存为 R2 私有对象。已配图的题目返回 `imageUrl`，客户端须携带 Bearer 令牌访问该后端地址。接口成功时返回图片字节和对应的 `Content-Type`。用户无法通过该地址访问他人的图片。

配图默认每个用户每天 20 次，以 UTC 自然日计。服务在请求上游之前为任务预留额度，同一个任务重跑沿用已预留的额度。上游或存储失败仍计入预留，以覆盖可能已提交的生成请求。

百炼和 R2 凭证是启动必填项。运行时配图遇到问题时，实际生成的题目仍以 `200 / completed` 返回，`result.imageNotices` 包含对应说明。

| 代码 | 含义 |
| --- | --- |
| `image_quota_unavailable` | 无法确认额度 |
| `image_quota_exhausted` | 当日配图额度已用完 |
| `image_quota_partial` | 剩余额度只够部分题目 |
| `image_generation_failed` | 尝试的图片均未完成生成或存储 |
| `image_generation_partial` | 部分图片未完成生成或存储 |

## HTTP 验收

用 [knowledge-images.http](../../test/http/knowledge-images.http) 重放上传、轮询、出题与配图读取。自动验收使用真实 PostgreSQL 与 pgvector，微信、Genkit 模型、DashScope 和 R2 使用 HTTP 替身。

| 场景 | 2026-12-06 实测结果 |
| --- | --- |
| 文档格式与大小限制 | TXT、Markdown 和 DOCX 可处理至 `ready`。PDF 上传返回 `400`，无效 UTF-8 在上传时返回 `400`，超大文件返回 `413`。 |
| 文档检索与归属 | 题目包含文档后半部分的档案编号；其他账号查询文档或引用它出题均返回 `404`。 |
| 配图与 R2 | AWS SDK 发送 R2 S3 签名上传与读取请求，当前用户可读取 PNG，匿名请求返回 `401`，另一用户返回 `404`。 |
| 配图额度 | 测试额度为 2 张，两个后端进程并发领取同一用户的任务时，合计只生成 2 张配图，额度耗尽的任务仍返回题目。 |
| 上游失败 | DashScope 请求失败、不受信任的图片地址和 R2 写入失败均返回配图提示，题目仍可作答。 |
| 重启与回归 | 文档、测验和 R2 配图仍可读取，前三批的 HTTP 自动验收全部通过。 |

在独立测试库中从第三批升级到第四批后，已有会话和带联网来源的测验仍可查询。另用真实硅基流动模型验证：从 27 个片段的虚构文档中检索资料后，实际生成的三道题覆盖了档案编号、首次登记日期和保管地点。

真实 DashScope 和 R2 的联调待配置凭证后运行。

R2 切换验收检查了 S3 路径式请求、SigV4 区域 `auto` 和图片字节。用 `r2.key_prefix` 上传后，修改配置并重启服务，已有图片仍可通过原来的鉴权地址读取。详情接口及配图额度回归同时通过。

补齐验收中，从已有 9 篇文档并发上传两份，分别得到 `202` 和 `409`。删除一篇后可以再次上传。引用文档的测验进行中返回删除冲突，任务完成后可删除文档，既有测验仍可读取。
