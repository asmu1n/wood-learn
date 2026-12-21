# 从微信登录到查看闯关结果

以一名用户上传一篇文档、开启联网搜索和配图、生成 5 道题并交卷为例。下文中的函数按执行顺序排列。遇到后台任务时，前一个请求已经把工作写入 PostgreSQL，下一步由独立运行的 worker 领取。前端轮询只读取进度。

| 用户看到的进度 | 前后端交接的标识 | 数据库里的事实 |
| --- | --- | --- |
| 登录成功 | token 对应 userId | user_sessions 保存令牌摘要和有效期 |
| 文件上传成功 | documentId | knowledge_documents 已保存全部切片，状态为 pending |
| 文档可选 | 同一 documentId | 状态为 ready，index_run_id 指向可检索的向量 |
| 正在生成题目 | taskId | quiz_tasks 保存请求，等待 worker 领取 |
| 可以作答 | quizId 与 taskId 相同 | quiz_tasks 已保存完整试卷及配图键 |
| 交卷后看到对错 | submissionId | quiz_submissions 已保存判分、讲解和经验值，复盘待生成 |
| 看到学习建议 | 同一 submissionId | worker 在该条作答记录上补充 feedback |

## 运行入口与协作边界

[main.go](../cmd/server/main.go) 把 Echo 路由、应用服务、仓储、事务管理器和外部客户端连接起来。两个后台循环随进程启动，共享停机信号，退出后释放数据库连接。

- [knowledge.WorkerPool.Run](../internal/app/knowledge/worker.go) 调用 [pool.RunPolling](../internal/pkg/pool/polling.go)，一个调度器串行领取，最多同时处理两篇文档。有空位才领，完成立即补位，无任务等 500 ms。
- [quiz.Worker.Run](../internal/app/quiz/worker.go) 分别用 pool.RunPolling 调度出题和复盘。每个实例中两条队列独立限制并发，默认各 3，完成后立即补位，空闲时等待 500 ms。
- [database.Manager.WithinTx](../internal/infra/database/tx.go) 把事务放进 context。应用层把回调收到的 ctx 传给不同仓储，仓储通过 Cli 或 WriteClient 使用同一事务。AfterCommit 在最外层提交成功后执行。外部模型请求在持锁事务之外执行。

## 1. 微信登录与后续鉴权

1. 小程序调用 [withSession → getSession](../../frontend/src/features/auth/session-manager.ts)。可用会话直接复用，缺少有效会话时并发请求共享一次登录。框架调用 [loginWithWeChat → Taro.login](../../frontend/src/features/auth/session.ts)，取得临时 code 并发送 `POST /api/auth/wechat/login`。
2. [user.Handler.login](../internal/httpapi/api/user/handler.go) → [user.Service.Login](../internal/app/user/service.go) → [wechat.Client.ExchangeCode](../internal/infra/wechat/client.go)。后端用 code 向微信换取身份。凭证无效时返回登录错误，微信服务不可用时返回服务错误。
3. [UserRepository.FindOrCreateUser](../internal/module/user/repo/user.go) 计算微信身份摘要，查询 users。并发首次登录时，wechat_subject 唯一约束阻止重复建号，插入冲突的一方重新查询用户 ID。
4. Login 生成 32 字节随机令牌，调用 tokenHash → CreateSession 保存摘要、用户 ID 和过期时间。客户端收到 token、userId、expiresAt，缓存在内存和本地存储。
5. 后续知识库、测验请求携带 Bearer token。[AuthRequired → Authenticate → SessionUser](../internal/httpapi/middleware/auth.go) 每次查库校验有效期，handler 经 GetLoginUserID 取出用户 ID 作为 ownerID。前端收到 401 后重新登录，核对用户一致才重放一次原请求。

## 2. 上传和索引分两步完成

### 请求内解析，提交后占用名额

[DocumentPage.add](../../frontend/src/features/knowledge/document-library.tsx) → chooseDocument → validateDocument → [uploadDocument](../../frontend/src/features/knowledge/api.ts) → `POST /api/knowledge/documents` → [Handler.upload](../internal/httpapi/api/knowledge/handler.go) → [bindUploadParams](../internal/httpapi/api/knowledge/params.go) → [knowledge.Service.Upload](../internal/app/knowledge/service.go)。

1. Upload 校验文件名、类型和原件大小。支持 TXT、Markdown、DOCX，最大 10 MiB。[Parser.Text](../internal/infra/document/parser.go) 提取最多 512 KiB 文本，DOCX 正文 XML 的读取上限为 8 MiB。split 归一化空白，每段最多 800 个字符，相邻重叠 120 个字符。解析失败或空文本在开始事务之前返回。
2. WithinTx → UserRepository.LockOwner → [CountDocuments → CreateDocument](../internal/module/knowledge/repo/document.go)。同一用户只剩一个名额时，第二个上传会等待第一个提交，再统计文档数。达到上限返回 409。每条文档占一个名额，插入回滚就不占名额，删除后释放。
3. 创建时一次写入元数据、chunks、chunk_count 和 pending。原件不入库。接口返回 202、documentId、实际片段数及 Location。此时索引仍待建立。

### 后台向量化，成功后发布

[claimEmbedding](../internal/app/knowledge/worker.go) → [ClaimEmbedding](../internal/module/knowledge/repo/embedding_job.go) → processEmbedding → [Indexer.IndexDocument → DocStore.Index → defineEmbedder 注册的动作](../internal/app/knowledge/rag.go) → FinishEmbedding。

- 领取时检查租约、状态、失败次数和模型指纹。多个实例同时读到同一文档时，以旧状态、旧 runID、租约等作为更新条件，只有更新成功的实例拿到任务。每次领取分配新的 runID。切换模型指纹也可以触发重建。
- 每篇文档调用一次 DocStore.Index。23 个片段拆成 10、10、3，最多 3 批并发。[DashScope Embed](../internal/infra/embedding/dashscope.go) 用响应 index 恢复批内顺序，[Pool.CollectResults](../internal/pkg/pool/result.go) 按提交顺序返回各批。应用校验数量和维度，保证第 i 个向量对应第 i 段原文。
- 插件写 document_chunk_vectors，随后 FinishEmbedding 校验用户、文档、模型、runID 和有效租约，将状态改为 ready。这是两个提交点。若在两者之间重启，租约过期后用新 runID 整篇重做。检索只读 ready 文档当前发布的轮次。旧向量会随文档删除而级联清理。
- 失败后等待 5 秒，复用已存切片整篇重试。连续失败 3 次仍为 pending，retryExhausted 为真。[DocumentPage.load](../../frontend/src/features/knowledge/document-library.tsx) 通过 listDocuments 轮询当前页，仍有可重试的 pending 文档才继续。点击重试索引调用 `POST /api/knowledge/documents/:documentId/retry` → Handler.retry → Service.RetryIndex → 仓储 RetryIndex，清零失败次数后重新轮询。

## 3. 从可用文档创建出题任务

[CreateQuizForm.create](../../frontend/src/features/quiz/create-quiz-form.tsx) → [createQuizTask](../../frontend/src/features/quiz/api.ts) → `POST /api/quizzes/tasks` → [Handler.createTask](../internal/httpapi/api/quiz/handler.go) → [quiz.Service.CreateTask](../internal/app/quiz/service.go)。

示例中的 documentId 要替换为上传后已就绪的文档 ID。webSearch 和 generateImages 两个开关都需选中。若另有指定网页，可再传 sourceUrls。

```json
{
  "topic": "结合文档与公开资料，考查光合作用的条件",
  "questionCount": 5,
  "difficulty": "mixed",
  "documentId": "0aa2d654-0af1-4a53-b8a7-c18b2689c817",
  "webSearch": true,
  "generateImages": true
}
```

1. CreateTask 校验主题、题数 3 至 10、难度和文档 UUID，规范化并去重最多 3 个网址。
2. WithinTx → LockReadyDocument → [QuizRepository.CreateTask](../internal/module/quiz/repo/quiz_task.go)。锁定当前用户的目标文档行并检查 ready 和 runID。归属不符或文档缺失返回 404，尚未就绪返回 409。任务行保存请求及文档 ID。
3. [knowledge.Service.Delete](../internal/app/knowledge/service.go) 也先锁同一文档，再由 HasActiveDocumentTask 检查待处理或运行中的任务。创建先提交时，删除看见活跃引用并返回 409。删除先提交时，创建找不到文档。锁在事务结束时释放，生成期间靠任务记录阻止删除。
4. 事务提交后 HTTP 返回 202 和 taskId，openQuiz 打开答题页。出题轮询器从数据库领取已提交的任务。

## 4. 文档、联网和生图如何汇合

[Worker.processTask](../internal/app/quiz/worker.go) 按以下顺序编排。ClaimTask 领取 pending 或租约到期的 running 任务，按旧状态及租约条件更新为 running。FinishTask 也匹配本轮租约，任务被接管后，旧执行者的结果无法覆盖新轮次。

### 4.1 私有资料

[ReadyDocument → Document → OwnedDocument](../internal/app/knowledge/service.go) 再次按用户读取文档。文档不可用时出题失败。文档可用后，References → [Retriever.Retrieve](../internal/app/knowledge/rag.go) 将主题向量化，通过 Genkit PostgreSQL 插件按 ownerID、documentID、指纹和已发布 runID 过滤，取最多 4 个相关片段。语义检索超时、报错或召回不足时，keywordReferences 用已有 chunks 做词项匹配，没有命中时取开头片段。knowledgeSource 记录文档 ID、文件名及实际引用段数。

### 4.2 公开资料和题目生成

[Flows.GenerateQuiz → f.quiz.Run](../internal/app/quiz/workflow/flows.go) → [webTools.collect](../internal/app/quiz/workflow/web.go) → [runWebTool](../internal/app/quiz/workflow/tools.go)。

1. 有指定 URL 时先调用 tavily_extract → [Client.Extract](../internal/infra/websearch/client.go)。开启联网搜索时再调用 tavily_search → Client.Search，查询使用主题。工具由业务流程显式调用，私有片段直接交给出题模型。
2. 按网址去重并截断参考资料，来源记入 sources。工具失败或返回空内容时记录 webNotices，继续使用可用材料。联网步骤与模型生成共享本次出题超时预算。
3. generate.Execute 把出题参数、网页 references 和私有 document 分别传入 [quiz-generate.prompt](../internal/app/quiz/workflow/prompts/quiz-generate.prompt)，获得结构化 QuizContent。两类资料均进入提示词，代码没有逐题核实事实或强制每题同时引用两类来源。
4. validateQuiz → validateQuestion 检查题数、题型、难度、选项唯一性、答案引用和讲解，统一分配 q1、q2 等题号。生成或校验失败则写 failed，只有通过校验的试卷才进入配图步骤。

### 4.3 额度和配图

[Worker.generateImages](../internal/app/quiz/worker_images.go) → [ImageQuota.ReserveImages](../internal/app/quiz/image_quota.go) → WithinTx → LockOwner → [FindImageGrant → UsedImageGrants → CreateImageGrant](../internal/module/quiz/repo/quiz_image_quota.go)。

- 按 UTC 自然日统计。已有同一 taskID 的授权时复用。首次授权取题数和剩余额度的较小值。假设 5 道题只剩 2 张额度，就仅尝试前两题，并附 image_quota_partial。用户行锁覆盖额度检查和授权写入，提交后再请求外部服务。
- Worker.generateImages → [Flows.GenerateImage](../internal/app/quiz/workflow/image.go) → [quiz-image.prompt](../internal/app/quiz/workflow/prompts/quiz-image.prompt) → ImageGenerator.GenerateImage → PutImage。输入由知识点和题干组成。百炼生成图片，R2 保存私有对象，试卷用 ImageKeys 记录题号对应的对象键。
- 额度按预留数量扣减，生图或存储失败后额度仍被占用。任务重跑可以复用授权，外部生成请求仍可能重复。额度不足、配图失败会附 imageNotices，文字题仍可作答。
- attach 等待所有配图尝试结束后，finishTask → FinishTask 才把完整测验写回 quiz_tasks 并发布 completed。前端在此之前看到 running。

## 5. 展示题目、作答和交卷

1. [答题页](../../frontend/src/pages/quiz/index.tsx) 调用 usePolling → getQuizTask → `GET /api/quizzes/tasks/:taskId` → Handler.task → [Service.Task → OwnedTask → publicQuiz](../internal/app/quiz/service.go)。completed 时返回题干、选项、来源和配图访问路径。正确答案、讲解和 R2 对象键留在服务端。
2. [QuestionImage](../../frontend/src/features/quiz/question-image.tsx) → downloadQuizImage → `GET /api/quizzes/:quizId/images/:questionId` → Handler.image → Service.Image → OwnedTask → OpenImage。后端核对用户、试卷状态和题号后读取私有图片。
3. [QuizAttempt.choose → move → submit](../../frontend/src/features/quiz/quiz-attempt.tsx) 收集选项和用时。首次交卷调用 newAttemptKey → saveAttempt，将答案与幂等键一起保存。网络中断时重试同一份作答。
4. submitQuiz → `POST /api/quizzes/:quizId/submissions` → Handler.submit → bindSubmissionKey → [Service.Submit → OwnedTask → grade](../internal/app/quiz/service.go)。后端读取已完成试卷，逐题校验答案数量、选项归属、重复项和耗时。多选题需要选项集合完全一致。经验值为 10 加上答对题数的两倍，5 题答对 4 题获得 18 点。
5. [SaveSubmission](../internal/module/quiz/repo/quiz_submission.go) 一次插入保存成绩、经验和历史记录，复盘初始状态 pending。唯一键为 owner_id 与 idempotency_key。首次成功返回 201。重放时读取原记录，sameAnswers 校验选项及耗时，内容相同返回 200 和原 submissionId，换试卷、答案或耗时返回 409。新幂等键代表另一次作答。

## 6. 即时成绩、异步复盘和历史回看

- **交卷即得成绩。** submitQuiz 缓存成绩，openReport 以 submissionId 打开[复盘页](../../frontend/src/pages/report/index.tsx)。getRecentScore 提供初始数据，ReportScore 展示成绩、正确选项和逐题讲解。
- **后台补充建议。** ClaimSubmission → [Worker.processReport](../internal/app/quiz/worker.go) → Task → Flows.GenerateFeedback → [quiz-feedback.prompt](../internal/app/quiz/workflow/prompts/quiz-feedback.prompt) → validFeedback → FinishSubmission。输入为已保存的试卷内容与判分结果。交卷接口写入记录后，由复盘轮询器领取。建议生成失败时复盘状态为 failed，已保存成绩仍可读取。
- **前端获取最终状态。** getReport → `GET /api/quizzes/submissions/:submissionId/report` → Handler.report → Service.Report → ownedSubmission → OwnedSubmission → reportStatus。ReportFeedback 展示建议或失败原因。[usePolling](../../frontend/src/hooks/use-polling.ts) 对 pending、running 约每 1.2 秒再查，达到 4 分钟提示继续查询。继续查询只触发读请求。
- **历史回看。** [getHistory → getHistoryDetail](../../frontend/src/features/history/api.ts) 分别访问 `GET /api/quizzes/submissions` 和 `GET /api/quizzes/submissions/:submissionId`。Service.History 分页读取作答，Service.SubmissionDetail 按归属合并原试卷、成绩、复盘和平均用时。已经完成的测验回看使用保存的试卷，删除原文档后仍可查看。

## 从异常现象定位代码

| 现象 | 优先核对 |
| --- | --- |
| 上传返回 202 后暂时不能选文档 | documentId 对应的 status、lease_until、embedding_failures 和 index_run_id，查看 ClaimEmbedding 与 FinishEmbedding |
| 题目有文档来源却缺少网页来源 | webSearch、sourceUrls、webNotices，查看 webTools.collect 的搜索与提取分支 |
| 配图数量少于题数 | 用 taskId 查 image_grants 和 imageNotices，区分额度不足与生成、存储失败 |
| 交卷超时，不确定是否成功 | 用保存的同一幂等键、答案和耗时重试，查看 SaveSubmission 的冲突分支 |
| 有分数却还没有建议 | 用 submissionId 查 quiz_submissions.status，分别检查 processReport 和 FinishSubmission |

[数据库字段说明](database.md) · [知识库与配图 HTTP 验收](../test/http/verify_knowledge_images.py) · [测验 HTTP 验收](../test/http/verify_quiz.py) · [并发与事务集成测试](../internal/infra/database/tx_integration_test.go)
