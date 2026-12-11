# 知识库应用模块

知识库负责私有文档的上传、异步解析、检索和删除。HTTP 契约见 [知识库与配图 API](../../../docs/api/knowledge-images.md)，[文档仓储](../../module/knowledge/repo/document.go) 通过 Ent 管理文档和任务状态。[rag.go](rag.go) 在应用层接入 Genkit，负责向量化、索引写入和语义检索。

## 检索组件

- `DefineRetriever` 调用一次 `postgresql.DefineRetriever`。后台 worker 使用返回的 DocStore 写入，出题使用同时返回的 Retriever 读取，两者指向物理表 `document_chunk_vectors`。
- Embedder 接收整组片段，每次模型请求最多 10 段，每篇最多同时执行 3 次请求。结果按原文位置合并。任一批失败会让插件在发送 SQL 前返回。

## 从上传到可出题

1. [Service.Upload](service.go) 校验文件名、类型和大小。在写事务里先锁定用户行，再检查文档数上限并写入待解析文档。文档内容上限是 10 MiB，每用户默认最多 10 篇。
2. [知识库 worker](worker.go) 通过租约领取文档，用 [解析器](../../infra/document/parser.go) 提取文本，按 800 个字符一段、相邻重叠 120 个字符切片。完成后保存片段或失败原因并清除原始上传内容。切片已保存的文档继续处于 `processing`，前端可根据已保存的 `chunkCount` 显示正在建立索引。
3. 同一个 worker 保存切片后立即尝试领取该文档的[索引租约](../../module/knowledge/repo/embedding_job.go)，为本轮生成新的 runID，把全部片段一次交给 `DocStore.Index`。插件完成向量化和批量插入后，worker 用一次有租约条件的更新，同时写入 `published_index_run_id` 并将文档置为 `ready`。
4. 测验应用服务在创建任务时锁定目标文档行，检查归属和就绪状态。真正生成时，测验 worker 通过 `ReadyDocument` 按用户再次读取就绪文档，再调用 `References`。

单个服务实例串行执行知识库任务。正在执行的模型请求会占用该实例的 worker，后续文档等待这一轮执行完成。单篇文档内的 Embedding 仍按批次并发。

## 文档检索

[Retriever.Retrieve](rag.go) 检查文档已发布的 runID、当前模型指纹和索引状态。插件按用户、文档、指纹和已发布 runID 过滤片段，使用余弦距离取前 K 条。开启 Genkit 输入输出追踪时，检索或索引动作可能包含私有片段。

每条向量保存原文和位置，唯一键为文档 ID、runID 和位置。插件写入和发布有两个提交点。worker 每轮也尝试领取一项到期的索引任务。向量化失败、重启恢复或切换模型时，直接读取已保存的切片，整篇重新向量化。旧租约无法发布，已写入但未发布的片段对出题不可见。旧轮次记录保留至文档删除时级联清除。连续三次索引失败后文档置为 `failed` 并返回失败原因。切换模型指纹后，领取重建任务时文档回到 `processing`。旧版本已解析但没有已发布 runID 的文档也要完成建索引后才可用于出题。

[Service.References](service.go) 最多选取 4 段。就绪文档在运行时遇到语义检索超时、失败或召回不足时，用文档记录中保存的原文做词项匹配。无相关词项时选取文档开头。召回片段用于测验提示词，结果中的 `knowledgeSource` 记录文档和实际引用数。

## 删除与并发

[Service.Delete](service.go) 先锁定当前用户的目标文档行，再检查是否有待处理或运行中的测验引用它。已有活跃任务时返回 `409`。删除时，PostgreSQL 通过外键在同一个事务里级联删除向量。删除可以和后台向量化交错，已经删除的文档无法再写入向量或发布索引状态。创建测验与删除的并发顺序见 [业务行锁](../../infra/README.md#业务行锁)。
