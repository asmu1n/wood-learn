# Wood Learn Go 后端

从 `apps/backend` 运行，使用 Go 1.26.5 或更高版本。Viper 默认加载完整的 [config.yml](config.yml)，监听 `127.0.0.1:8080`。可用 `-config /path/to/config.yml` 指定另一份完整配置文件。

YAML 中的 `${变量名}` 声明该字段从环境读取。敏感字段使用占位符，普通字段可直接填写。服务启动时读取所选 YAML 同目录的可选 `.env`，进程环境优先，包括显式设置为空的变量。只有 YAML 显式引用的变量参与配置。需要由环境注入监听地址时，可在 `http` 段写 `address: "${HTTP_ADDR}"`。

## 目录结构

| 路径 | 职责 |
| --- | --- |
| `cmd/server` | 加载配置，组装客户端、仓储、服务和 HTTP 路由，管理 worker 生命周期 |
| `internal/httpapi` | HTTP 请求绑定、鉴权与响应 |
| `internal/app/{quiz,knowledge,user}` | 用例编排和后台任务 |
| `internal/app/quiz/workflow` | Genkit 出题和复盘流程、联网工具注册、出题、复盘与配图的 Dotprompt |
| `internal/module/{quiz,knowledge,user}` | 领域模型、规则和仓储接口，各领域的 `repo` 子目录提供 PostgreSQL 实现，知识库的语义索引位于 `knowledge/repo/semantic` |
| `internal/infra` | PostgreSQL 连接、Ent 初始化和事务管理，以及 Genkit、DashScope 生图、R2、Tavily、WeChat 和文档解析适配 |
| `internal/port` | 应用使用的外部能力接口 |
| `ent` | 数据库 schema 和 Ent 生成代码 |

出题、复盘与配图模板位于 [workflow/prompts](internal/app/quiz/workflow/prompts)，由 Go 嵌入服务二进制，改动模板后重新构建即可。出题和复盘的输入与输出 schema 由工作流注册，模型配置从 `config.yml` 读取。Tavily 搜索和网页提取由出题流程根据请求执行，各至多调用一次。配图流程将渲染后的提示词交给 DashScope 客户端。

## 数据库事务

应用层统一用 `WithinTx` 声明事务边界并选择何时加锁。仓储通过客户端访问接口使用传入的 context 执行 SQL。配图额度、文档上传和删除、测验历史的事务均在各自的应用用例内。嵌套的应用用例共享事务，内层失败会将外层标记为只能回滚。事务回调顺序执行，事务 context 只在回调范围内使用。

- `WriteTx` 使用 `READ COMMITTED`，适用于可重放的数据库操作。PostgreSQL 报告死锁或序列化失败时，管理器最多执行三次。按用户检查和消耗额度的路径会先锁定用户行。
- `ReadSnapshot` 使用只读的 `REPEATABLE READ`，用于让历史总数和列表来自同一快照。
- `WriteTxOnce` 使用 `READ COMMITTED` 并只执行一次。用于需要单次执行的写入。
- `AfterCommit` 在事务提交成功后按登记顺序执行。事务外立即执行。出题请求提交后用它唤醒本地 worker，定时轮询继续覆盖其他进程提交的任务。

## 启动答题服务

准备一个安装了 pgvector 的 PostgreSQL 18 数据库。服务启动时启用 `vector` 扩展，并由 Ent 创建或更新所需的表。数据库用户需要迁移和读写权限。使用托管服务时，可以先由管理员启用扩展。默认的 `database.dsn` 和 `llm.api_key` 分别引用 `POSTGRES_DSN` 和 `SILICONFLOW_API_KEY`。两个变量同时缺失或留空时启动健康检查模式，只提供一个会报配置错误。答题和学习记录接口需要微信登录。

本地可启动带 pgvector 的 PostgreSQL 容器。先在当前终端设置 `POSTGRES_PASSWORD`，再执行：

```sh
docker run -d --name wood-learn-postgres \
  -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=wood -e POSTGRES_PASSWORD -e POSTGRES_DB=wood_learn \
  -v wood-learn-postgres-data:/var/lib/postgresql pgvector/pgvector:pg18
```

`config.yml` 的 `wechat` 段包含小程序 AppID、微信登录地址、超时和令牌有效期。本地联调时，从 [环境变量模板](.env.example) 建立 `.env`，填入 PostgreSQL 连接串、硅基流动 API Key 和微信 AppSecret。连接串或密钥含 `#`、`$` 等字符时，用单引号包裹整个值。

```sh
if [ ! -f .env ]; then (umask 077; cp .env.example .env); fi
go run ./cmd/server
```

| 配置字段 | 默认引用 | 用途 |
| --- | --- | --- |
| `database.dsn` | `POSTGRES_DSN` | PostgreSQL 连接串，示例见 `.env.example` |
| `llm.api_key` | `SILICONFLOW_API_KEY` | 硅基流动 API Key |
| `wechat.app_secret` | `WECHAT_APP_SECRET` | 启用微信登录的答题服务时注入 |
| `tavily.api_key` | `TAVILY_API_KEY` | 可选，Tavily 搜索和网页提取凭证 |
| `images.api_key`、`rag.embedding.api_key` | `DASHSCOPE_API_KEY` | 可选，百炼文生图和 Embedding 共用的凭证 |
| `r2.access_key_id`、`r2.secret_access_key` | `APP_R2_ACCESS_KEY_ID`、`APP_R2_SECRET_ACCESS_KEY` | 可选，上传和读取私有题目配图的 R2 S3 API 凭证 |

`config.yml` 的 `llm` 段配置供应商、API 地址、模型和调用超时。默认用 Genkit 的 OpenAI 兼容插件连接硅基流动，模型为 `deepseek-ai/DeepSeek-V4.1-Flash`。出题任务和复盘任务各有 `90s` 的执行预算。

`tavily` 段配置联网开关、API 地址和检索预算，默认检索预算为 `8s`。任务通过 `webSearch` 或 `sourceUrls` 启用联网，检索时间计入出题任务的总预算。关闭 Tavily 或缺少密钥时，联网任务会按主题出题并返回降级提示。

`knowledge` 段配置每用户文档上限（默认 10 篇）、文档解析超时和 PDF 转文本命令。解析 PDF 需要运行环境提供 Poppler 的 `pdftotext`。TXT、Markdown 和 DOCX 在 Go 进程中解析。

使用配图时，在 `r2.account_id` 和 `r2.bucket` 填写 Cloudflare Account ID 和私有桶名称，凭证沿用 `project-template` 的 `APP_R2_ACCESS_KEY_ID` 和 `APP_R2_SECRET_ACCESS_KEY`。服务默认从 Account ID 推导 S3 端点，也可用 `r2.endpoint` 指定端点。`r2.key_prefix` 只影响新上传的对象，`r2.timeout` 控制单次存储请求的超时。[Cloudflare R2 Go SDK 配置](https://developers.cloudflare.com/r2/examples/aws/aws-sdk-go/)

`images` 段配置 DashScope 端点、模型、图片下载域名、超时、每日额度和并发数。默认通过 DashScope 同步接口调用 `qwen-image-3.0`，与 Embedding 共用 `DASHSCOPE_API_KEY`。该凭证需要有权调用两个模型。配图有独立于出题的执行预算，客户端通过带登录令牌的配图接口访问 R2 中的私有对象。[百炼图像生成接口](https://help.aliyun.com/zh/model-studio/qwen-image-generation-and-editing-api-reference)

从此前的 COS 配置切换时，将本地配置里的 `images.cos_bucket_url` 换成 `r2` 配置。如果已有需要保留的配图，将旧对象按原始对象键和 `Content-Type` 复制到目标 R2 桶。数据库已保存对象键，读取旧图片时会直接使用该键。

如果出现 `compile: version ... does not match go tool version ...`，且 `GOROOT` 指向另一套 Go 安装，可用 `env -u GOROOT go run ./cmd/server` 启动。

出题和复盘由进程内 worker 从 PostgreSQL 领取。执行中的任务可在租约过期后重新领取。修改 `ent/schema` 后运行 `go generate ./ent` 更新生成代码。

## 文档语义检索

`rag` 段配置检索预算和百炼 Embedding 参数。默认使用 `text-embedding-v4`，向量维度固定为 1024。通过后端同目录的 `.env` 注入 `DASHSCOPE_API_KEY`。

文档首次用于出题时按需生成片段向量。PostgreSQL 保存片段位置、Embedding 指纹和向量，检索限定在当前用户的指定文档内，按精确余弦距离取最多四段。切换 Embedding 地址或模型会产生新的指纹并按需重新索引。检索超过 `rag.timeout`、供应商调用失败或缺少密钥时，使用词项匹配。删除文档时，PostgreSQL 在同一事务中级联删除该文档的向量。

## 日志

通过 `config.yml` 的 `app` 段配置日志，统一输出到标准错误流。旧配置省略 `app` 段时沿用以下默认值。

| 配置字段 | 默认值 | 可选值或用途 |
| --- | --- | --- |
| `app.name` | `wood-learn` | 日志中的 `service` 字段 |
| `app.log_level` | `info` | `debug`、`info`、`warn`、`error` |
| `app.log_format` | `text` | `text` 用于本地查看，`json` 用于日志采集 |

按 `module`、`purpose` 和 `event` 筛选启动、HTTP 请求、出题、复盘和文档解析事件。HTTP 日志记录路由模板、状态码、毫秒耗时和响应头中的 `X-Request-ID`。传入的请求 ID 可使用 1 到 64 个字母、数字或 `._:-`，首字符须为字母或数字。缺省或无效时由服务生成。请求日志省略查询参数、正文和认证头，系统错误日志保留错误类型。

## HTTP 验收

- 进程检查及路由错误见 [health.http](test/http/health.http)。
- 微信登录、个人档案、闯关历史及幂等契约见 [用户与学习记录 API](docs/api/users.md)，可用 [user.http](test/http/user.http) 发送请求。
- 答题接口、状态和错误码见 [API 契约](docs/api/quiz.md)，可用 [quiz.http](test/http/quiz.http) 发送请求。
- 来源字段和降级语义见 [联网增强出题 API](docs/api/web-quiz.md)，可用 [web-quiz.http](test/http/web-quiz.http) 验证搜索和提取。
- 私有文档、配图地址和额度规则见 [知识库与配图 API](docs/api/knowledge-images.md)，可用 [knowledge-images.http](test/http/knowledge-images.http) 重放完整流程。

自动验收使用一个独立的临时 PostgreSQL 数据库。脚本启动实际服务和上游替身，包括配图用例的 DashScope 与 R2，并打印实际 HTTP 响应。运行会向测试库写入用户、文档和作答记录。

```sh
go build -o /tmp/wood-learn-server ./cmd/server
WOOD_TEST_POSTGRES_DSN='postgres://wood:your-password@127.0.0.1:5432/wood_learn_test?sslmode=disable' \
  go test ./internal/infra/database -count=1
WOOD_TEST_POSTGRES_DSN='postgres://wood:your-password@127.0.0.1:5432/wood_learn_test?sslmode=disable' \
  python3 test/http/verify_quiz.py /tmp/wood-learn-server
WOOD_TEST_POSTGRES_DSN='postgres://wood:your-password@127.0.0.1:5432/wood_learn_test?sslmode=disable' \
  python3 test/http/verify_knowledge_images.py /tmp/wood-learn-server
```

使用真实供应商时，从小程序取得一次性登录 `code`，用 `user.http` 换取令牌，再重放 `quiz.http` 核对题量和评分。模型生成的反馈文字可以变化。
