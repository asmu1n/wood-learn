# 测验应用模块

该模块处理出题、作答、复盘和学习记录。HTTP 请求进入 [测验 handler](../../httpapi/api/quiz/handler.go)，由应用服务编排，[测验仓储](../../repo/quiz/) 保存任务、作答和配图授权。接口字段见 [测验 API](../../../docs/api/quiz.md) 和 [联网出题 API](../../../docs/api/web-quiz.md)。

## 出题

1. [Service.CreateTask](service.go) 校验主题、题量、难度和网页来源。有私有文档时，它在同一个写事务中锁定目标文档行，检查文档归属和就绪状态，再写入待处理任务。锁的范围见 [业务行锁](../../infra/README.md#业务行锁)。
2. [Worker.Run](worker.go) 独立轮询出题和复盘，单实例并发上限分别由 `quiz.task_concurrency` 和 `quiz.report_concurrency` 控制，均默认为 3，空闲轮询间隔为 500 ms。claimTask 领取任务后交给 processTask。有文档时先向 [知识库模块](../knowledge/README.md) 取参考片段，然后运行出题流程并校验题量、题型和答案。定时轮询负责领取其他进程提交的任务以及租约已过期的任务。
3. Worker 在题目通过校验后按需尝试配图，最后保存任务结果。查询接口通过 `publicQuiz` 返回可作答视图，正确答案和讲解在提交作答后提供。

## 工作流与参考资料

[flows.go](workflow/flows.go) 注册 Genkit 出题和复盘 flow，[web_tools.go](workflow/web_tools.go) 注册 Tavily 搜索和网页提取工具，[prompts](workflow/prompts/) 保存出题、复盘和配图模板。模板随二进制构建嵌入，由类型化输入注入业务数据。

联网检索由服务端按请求执行，搜索与网页提取各至多一次，并共享 Tavily 超时。联网耗时计入出题模型调用预算，文档检索和配图各有独立预算。查询来自主题，提取链接来自用户指定的来源。私有文档片段进入出题模板，Tavily 请求仍只使用主题或链接。工具失败时，流程继续出题并在结果中提供降级提示。

## 作答与复盘

- [Service.Submit](service.go) 读取当前用户的已完成测验并由服务端判分。每道题必须提交一份作答，多选题按选项集合精确匹配。首次提交写入成绩和经验值，经验值为 `10 + 2 × 正确题数`。
- 幂等键按用户生效。相同测验、所选选项及逐题耗时一致时返回已保存结果。复用幂等键提交不同作答时返回冲突。未传耗时与传入 0 毫秒是不同的提交。
- [Worker.processReport](worker.go) 用已保存的题目与逐题成绩生成学习建议。复盘状态独立于判分结果，生成失败时原成绩仍可查询。
- [Service.History](service.go) 在只读快照中查询总数和当前页。历史详情包含作答和已记录耗时的均值。

## 配图

[ImageQuota.ReserveImages](image_quota.go) 在写事务里锁定用户、按任务查重、汇总 UTC 当日额度并保存本次授权。任务重试沿用已有授权。事务结束后，[Worker.generateImages](worker.go) 按配置并发调用百炼，生成的图片上传到私有 R2。额度不足或图片服务失败时，题目仍可作答，结果附带配图提示。图片读取需要当前用户拥有对应测验。
