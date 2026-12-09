# 第一批 · 核心答题 API

业务响应沿用 Echo 模板的 `{"code":0,"data":...,"message":"ok"}`。错误响应的 `data` 为 `null`。所有答题接口需要微信登录后取得的 Bearer 令牌，任务和作答只对创建者可见。所有测验路由统一使用 `/api/quizzes` 前缀。登录、个人档案和重试契约见 [用户与学习记录 API](users.md)。

| 请求 | 成功状态 | 响应内容 |
| --- | --- | --- |
| `POST /api/quizzes/tasks` | `202` | `taskId`，`Location` 指向任务查询地址 |
| `GET /api/quizzes/tasks/{taskId}` | `200` | `taskId`、`status`，以及完成时的 `result` 或失败时的 `error` |
| `GET /api/quizzes/{quizId}/images/{questionId}` | `200` | 已生成的私有配图字节和图片类型 |
| `POST /api/quizzes/{quizId}/submissions` | 首次 `201`，重试 `200` | `submissionId`、`quizId`、`correctCount`、`questionCount`、`results`、`experienceGained` 和 `createdAt`，`Location` 指向复盘地址 |
| `GET /api/quizzes/submissions?page=1&pageSize=10` | `200` | 当前用户的作答历史，包含 `items`、`total`、`page` 和 `pageSize` |
| `GET /api/quizzes/submissions/{submissionId}` | `200` | 作答详情，包含 `topic`、`quiz`、`report` 和可选的 `averageDurationMs` |
| `GET /api/quizzes/submissions/{submissionId}/report` | `200` | 评分字段和复盘 `status`，以及完成时的 `feedback` 或失败时的 `error` |

## 出题

```json
{"topic":"Go 基础","questionCount":3,"difficulty":"easy"}
```

`topic` 在去除首尾空白后须包含 1 至 2000 个字符。必填的 `questionCount` 为 3 至 10 的整数。`difficulty` 支持 `easy`、`medium`、`hard` 和 `mixed`，省略时采用 `mixed`。使用 `webSearch` 或 `sourceUrls` 可启用[联网增强出题](web-quiz.md)。使用 `documentId` 或 `generateImages` 可启用[私有文档出题或配图](knowledge-images.md)。

查询以 `pending`、`running` 表示进行中，以 `completed`、`failed` 表示终态。完成后的 `result` 有 `quizId`、`title`、`summary` 和 `questions`。出题时用 `taskId` 轮询任务。完成后，从 `result.quizId` 取得提交作答和读取配图使用的测验 ID。当前两个 ID 的值相同。作答前的题目包含 `id`、`type`、`stem`、`options`、`difficulty` 和 `knowledgePoint`。选项字段为 `id` 和 `text`。

已有任务因模型超时、上游失败或无效输出进入 `failed` 后，任务查询仍返回 HTTP `200` 和业务码 `0`，在 `data.error` 给出原因。

## 作答与复盘

```json
{
  "answers": [
    {"questionId":"q1","selectedOptionIds":["A"],"durationMs":1200},
    {"questionId":"q2","selectedOptionIds":["C","A"]},
    {"questionId":"q3","selectedOptionIds":["B"]}
  ]
}
```

每题须提交一次。`single` 和 `judge` 只接收一个选项，`multiple` 接收一个或多个选项。选项须属于该题且不能重复。多选题仅在所选项与答案集合相同时得分，顺序无关。提交必须携带 UUID 格式的 `Idempotency-Key`。同次作答用同一键重试，已保存的作答与经验值保持一致。

`results` 按题目顺序返回，每条包含 `questionId`、`selectedOptionIds`、`correctOptionIds`、`correct` 和 `explanation`。服务端先保存评分，再异步生成复盘。复盘查询在所有状态都返回同一份评分。完成时，`feedback` 包含 `summary` 和 `recommendations`。

每题可选填 `durationMs`，须为非负整数毫秒。该值按提交原样保存，并出现在逐题结果中。客户端重试同一次作答时应保留原始耗时值。

| 失败场景 | HTTP 状态 | 业务码或任务状态 |
| --- | --- | --- |
| 空主题、题量超限、缺题、重复选项或选项不存在 | `400` | `40000` |
| 任务或作答不存在，或测验尚未生成 | `404` | `40001` |
| 模型超时、输出无效或复盘生成失败 | `200`（查询） | `0`，`data.status` 为 `failed` |
| 未分类的服务端错误 | `500` | `50000` |

## 作答历史

历史按创建时间倒序排列。省略 `page` 或 `pageSize` 时分别使用 1 和 10。`page` 须为 1 至 1000000 的整数，`pageSize` 须为 1 至 50 的整数，传空值或超出范围返回 `400 / 40000`。每条包含 `submissionId`、`quizId`、`title`、`correctCount`、`questionCount`、`experienceGained`、`reportStatus` 和 `createdAt`。

历史详情按作答 ID 区分同一测验的不同尝试。`quiz` 包含题干和选项，`report` 包含逐题结果与复盘。`averageDurationMs` 只统计提供了耗时的题目，未提供耗时时省略该字段。

## HTTP 验收

[quiz.http](../../test/http/quiz.http) 提供逐步请求，按实际返回的 ID、选项和题型填写变量与答案。[verify_quiz.py](../../test/http/verify_quiz.py) 使用固定模型响应自动断言完整流程、失败场景和服务重启后的数据。运行方式见 [后端 README](../../README.md)。

2026-12-06 在 MySQL 8.4 和本地模型替身上通过验收。下表摘录实际结果，省略动态 ID 和逐题详情。

| 场景 | 实测响应 |
| --- | --- |
| 出题和查询 | `202 / code 0`，轮询得到 `200 / completed`，三道题均隐藏答案和讲解 |
| 判分与复盘 | `201 / code 0`，得分 `2/3`，逐题结果为正确、正确、错误；`200 / completed` 的复盘返回同一份评分 |
| 输入和资源错误 | 空主题、题量超限、缺题、无效或重复选项均返回 `400 / 40000`，不存在的任务或复盘返回 `404 / 40001` |
| 模型超时或无效输出 | `200 / failed`，超时响应中的 `error` 为 `出题失败，模型响应超时` |
| 复盘上游失败 | `200 / failed`，`error` 为 `复盘生成失败，请稍后重试`，保留已提交的 `0/3` 评分 |
| 服务重启 | 查询返回相同的测验、成功复盘和失败复盘数据 |

同日使用默认配置连接真实硅基流动 API，模型为 `deepseek-ai/DeepSeek-V4.1-Flash`。出题返回 `202`，轮询得到 `200 / completed` 和三道题，提交作答返回 `201`。复盘返回 `200 / completed`，包含复习建议，评分与提交响应一致。
