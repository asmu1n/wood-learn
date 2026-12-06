# 第三批 · 联网增强出题

沿用[答题接口](quiz.md)和微信登录令牌。提交请求返回 `202`，随后通过任务地址查询出题结果。

```json
{
  "topic": "Go slices 的增长与底层数组",
  "questionCount": 3,
  "difficulty": "easy",
  "webSearch": true,
  "sourceUrls": ["https://go.dev/blog/slices-intro"]
}
```

| 字段 | 行为 |
| --- | --- |
| `webSearch` | 可选，默认为 `false`。设为 `true` 时将主题交给 Tavily Search。 |
| `sourceUrls` | 可选，最多 3 个公开 HTTP/HTTPS 链接。指定后调用 Tavily Extract；重复链接只提取一次。 |
| 两个字段都提供 | 提取指定网页并搜索主题。两种方式取到的资料合并去重。 |
| 两个字段都省略 | 直接按主题出题。 |

无法解析的链接、非 HTTP(S) 链接、内网 IP、localhost 和带身份信息的链接返回 `400 / 40000`。原样粘贴在 `topic` 中的 URL 视为普通主题文本。把要提取的链接放入 `sourceUrls`。

后端通过 Genkit 调用 `tavily_search` 和 `tavily_extract`，每个任务各执行至多一次。网页摘录总长最多 3,000 个字符，作为参考资料交给模型。来源由工具结果记录，模型负责生成题目。可选的 `result.sources` 包含 `url`、`kind`（`search` 或 `extract`）和供应商返回时的 `title`。作答前的响应继续隐藏正确答案和解释。

## 降级结果

Tavily 不可用时，继续使用已获得的材料出题。没有材料时，按主题出题。只要生成成功，任务查询仍返回 `200 / code 0 / status: completed`，并通过 `result.webNotices[].code` 和 `message` 说明降级情况。

| 代码 | 触发条件 |
| --- | --- |
| `web_unavailable` | Tavily 被关闭或缺少凭证 |
| `search_unavailable` | 搜索请求超时或失败 |
| `search_empty` | 搜索返回空结果或缺少可用内容 |
| `extract_unavailable` | 提取请求超时或失败 |
| `extract_empty` | 指定的链接均未取得可用内容 |
| `extract_partial` | 仅部分链接取得可用内容 |

模型出题本身失败时，继续沿用已有的 `status: failed` 契约。服务重启后仍可查询已保存的来源和降级提示。

## HTTP 验收

2026-12-06 使用真实 MySQL 8.4、Tavily 响应替身和模型替身完成测试。

| 用例 | 实测结果 |
| --- | --- |
| 搜索固定材料 | 题目包含网页给出的启动日期，查询返回 `kind: search` 的来源 |
| 提取指定 URL | 题目包含页面给出的档案编号，查询返回 `kind: extract` 的来源 |
| 搜索与提取同时启用 | 题目包含两类资料中的信息，部分链接失败时返回 `extract_partial` |
| 搜索、提取失败或返回空结果 | 出题完成并返回对应降级提示，未填写来源 |
| 未启用联网、关闭配置、无凭证、无效链接 | 普通出题无 Tavily 请求；关闭配置或缺少凭证时返回 `web_unavailable`；无效链接返回 `400` |
| 持久化 | 重启后仍可读回来源和降级提示。第二批创建的测验和会话在升级后可继续读取，第一、二批 HTTP 验收同时通过。 |

同日将 Tavily 替身提供的固定材料交给真实硅基流动模型 `deepseek-ai/DeepSeek-V4.1-Flash`，实际返回的三道题覆盖了搜索资料中的启动日期和指定网页中的档案编号。

使用 [web-quiz.http](../../test/http/web-quiz.http) 重放手动请求，或按 [后端 README](../../README.md) 运行自动验收。真实 Tavily 调用待配置 `TAVILY_API_KEY` 后验证。
