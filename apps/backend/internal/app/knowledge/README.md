# 知识库应用模块

知识库负责私有文档的上传、异步解析、检索和删除。HTTP 契约见 [知识库与配图 API](../../../docs/api/knowledge-images.md)，数据读写由 [文档仓储](../../module/knowledge/repo/document.go) 和 [向量仓储](../../module/knowledge/repo/semantic/) 实现。

## 从上传到可出题

1. [Service.Upload](service.go) 校验文件名、类型和大小。在写事务里先锁定用户行，再检查文档数上限并写入待解析文档。文档内容上限是 10 MiB，每用户默认最多 10 篇。
2. [Worker.process](worker.go) 通过租约领取文档，用 [解析器](../../infra/document/parser.go) 提取文本，按 800 个字符一段、相邻重叠 120 个字符切片。完成后保存片段或失败原因并清除原始上传内容。文档状态依次经历 `pending`、`processing` 和 `ready` 或 `failed`。
3. 测验应用服务在创建任务时锁定目标文档行，检查归属和就绪状态。真正生成时，测验 worker 通过 `ReadyDocument` 按用户再次读取就绪文档，再调用 `References`。

## 文档检索

[Retriever.Search](retrieval.go) 将主题向量化，并在缺少当前 Embedding 指纹的向量时按需补齐文档片段。指纹由供应商地址、模型和维度计算。向量保存后，pgvector 在当前用户的指定文档内按余弦距离排序，位置再映射回文档片段。

[Service.References](service.go) 最多选取 4 段。未启用语义检索、缺少密钥、调用超时或向量检索出错时，使用词项匹配。无相关词项时选取文档开头。召回片段用于测验提示词，结果中的 `knowledgeSource` 记录文档和实际引用数。

## 删除与并发

[Service.Delete](service.go) 先锁定当前用户的目标文档行，再检查是否有待处理或运行中的测验引用它。已有活跃任务时返回 `409`。删除时，PostgreSQL 通过外键在同一个事务里级联删除向量。创建测验与删除的并发顺序见 [业务行锁](../../infra/README.md#业务行锁)。
