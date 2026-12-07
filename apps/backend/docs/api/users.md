# 第二批 · 用户与学习记录 API

业务响应沿用 `{"code":0,"data":...,"message":"ok"}`。除登录与健康检查外，以下接口和[答题接口](quiz.md)均要求 `Authorization: Bearer <token>`。

| 请求 | 成功状态 | 响应内容 |
| --- | --- | --- |
| `POST /api/auth/wechat/login` | `200` | 输入 `{"code":"wx.login() 返回的一次性凭证"}`，取得 `userId`、`token`、`expiresAt` |
| `GET /api/me` | `200` | `id`、`nickname`、`avatarUrl`、`totalXp`、`submissionCount`、`correctCount`、`questionCount`、`averageAccuracy` |
| `PATCH /api/me` 或 `POST /api/me` | `200` | 修改当前用户的 `nickname` 和/或 `avatarUrl`，返回完整档案。小程序使用 `POST`。 |
| `GET /api/me/submissions?page=1&pageSize=10` | `200` | `items`、`total`、`page`、`pageSize`；默认每页 10 条，最多 50 条 |
| `GET /api/me/submissions/{submissionId}` | `200` | 原始 `topic`、含题干和选项的 `quiz`、含逐题结果与反馈的 `report`，有耗时时返回 `averageDurationMs` |
| `GET /api/submissions/{submissionId}/report` | `200` | 对应作答的评分、逐题结果和复盘状态 |

历史条目包含 `submissionId`、`quizId`、`title`、`correctCount`、`questionCount`、`experienceGained`、`reportStatus`、`createdAt`，按创建时间倒序排列。

资料编辑可只提供一个字段。昵称最多 100 个字符，头像须是最多 500 字节的 HTTP(S) URL。传空字符串清空对应字段。`averageAccuracy` 为每次作答正确率的平均值，四舍五入为整数百分比。

历史详情使用作答 ID 区分同一测验的不同尝试。逐题结果包含保存的 `durationMs`，`averageDurationMs` 只对已提交耗时的题目取平均。旧记录和未提供耗时的题目省略耗时字段。

微信登录通过 `code2Session` 换取身份，同一小程序下的同一微信账号始终对应同一个用户 ID。后端签发有时效的随机令牌，MySQL 只保存令牌哈希。无效、已使用的微信凭证以及无效、过期或缺失的令牌返回 `401 / 40100`。微信服务不可用时，登录返回 `503 / 50300`。

出题任务、测验和作答归创建者所有。其他用户访问返回 `404 / 40001`。升级前产生的匿名记录保留在 MySQL，因缺少用户归属，个人接口不会返回这些记录。

## 幂等提交和经验值

`POST /api/quizzes/{quizId}/submissions` 需要非零 UUID 格式的 `Idempotency-Key`。首次提交返回 `201`。同一用户用同一键重试相同测验、答案和耗时，返回 `200`，作答 ID、分数和经验值保持相同。题目和多选选项的提交顺序不影响重试判断。同一键用于其他有效作答返回 `409 / 40900`；缺少或无效的键返回 `400 / 40000`。

每次有效作答获得 `10 + 2 × 正确题数` XP。作答、历史和经验值由同一个持久化记录产生，成功判分即计入，异步复盘失败时仍可查询。同一测验重新作答时，客户端为这次新作答创建新的键。

## HTTP 验收

可用 [user.http](../../test/http/user.http) 重放登录和个人查询，并用 [quiz.http](../../test/http/quiz.http) 提交作答及重试。自动验收通过 [verify_quiz.py](../../test/http/verify_quiz.py) 对接真实 MySQL、微信替身和模型替身。

2026-12-06 使用 MySQL 8.4 实测，首版数据库升级后保留 3 条旧出题任务和 2 条旧作答。已登录用户查询这些匿名记录时返回 `404`。

| 场景 | 实测响应 |
| --- | --- |
| 登录与会话 | 同一微信身份换取新令牌时保持同一用户 ID。已使用的微信凭证、伪造令牌和过期令牌均返回 `401 / 40100`。 |
| 资源隔离 | 匿名访问答题与历史接口返回 `401`。第二个用户访问他人的任务、提交或复盘返回 `404 / 40001`，自己的历史为空。 |
| 并发重试 | 同一键发出 6 个并发请求，得到 1 个 `201` 和 5 个 `200`，均返回同一作答 ID；数据库只计入 1 条记录和 14 XP。 |
| 冲突与新作答 | 同一键改用不同答案返回 `409 / 40900`。使用新键作答后，历史共 2 条，累计 24 XP。 |
| 持久性 | 服务重启后，既有令牌、历史、复盘和经验值仍有效，同一键重放仍返回原作答。 |

真实微信登录待使用小程序 AppID、AppSecret 和新获取的一次性 `code` 验证。

补齐验收使用 MySQL 8.4，验证昵称与头像的独立修改、逐题 `0` 毫秒和未提供耗时的区别、历史详情的跨账号访问，以及重启后查询。独立数据库从此前的 Go 版本升级后，旧令牌、成绩和作答重放保持有效，原无耗时记录仍可查询。
