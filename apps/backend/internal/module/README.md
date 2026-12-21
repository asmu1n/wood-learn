# 领域模型与持久化

各领域的模型和仓储接口定义在 `internal/module/<领域>`，对应的 PostgreSQL 实现位于 [internal/repo](../repo/) 下的同名子目录。应用层通过接口组织用例与事务，仓储使用传入的 context 获取 Ent Client。

| 领域 | 持久化内容和关键约束 |
| --- | --- |
| [quiz](quiz/) | 出题任务、作答、历史与配图授权。提交按用户和幂等键去重，配图授权按任务去重。[测验仓储](../repo/quiz/)在任务领取和完成时通过状态与租约限制更新 |
| [knowledge](knowledge/) | 私有文档、解析切片及向量索引状态。[文档仓储](../repo/knowledge/) 通过 Ent 管理文档、任务租约和索引发布。向量由[知识库应用层](../app/knowledge/rag.go)读写，文档删除时由外键级联清理 |
| [user](user/) | 用户、会话与档案。会话保存令牌哈希。[用户仓储](../repo/user/)提供按用户加行锁的操作，供应用层协调配额、文档数量及文档删除和创建测验的并发请求 |

数据库定义以 [Ent schema](../../ent/schema/) 为准，修改后通过 `go generate ./ent` 更新生成代码。事务模式与客户端选择见 [基础设施文档](../infra/README.md)，各用例的执行顺序见 [测验](../app/quiz/README.md)、[知识库](../app/knowledge/README.md) 和 [用户](../app/user/README.md)。
