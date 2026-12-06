# Wood Learn Go 后端

从 `apps/backend` 运行，使用 Go 1.26.5 或更高版本。Viper 默认加载完整的 [config.yml](config.yml)，监听 `127.0.0.1:8080`。可用 `-config /path/to/config.yml` 指定另一份完整配置文件。

YAML 中的 `${变量名}` 声明该字段从进程环境读取。敏感字段使用占位符，普通字段可直接填写。需要由环境注入监听地址时，在 `http` 段写 `address: "${HTTP_ADDR}"`。服务按实际引用的字段读取变量，支持自定义变量名。

## 启动答题服务

准备一个 MySQL 8.4 数据库。服务启动时由 Ent 创建或更新所需的表，配置的用户需要该库的迁移和读写权限。默认的 `database.dsn` 和 `llm.api_key` 分别引用 `MYSQL_DSN` 和 `SILICONFLOW_API_KEY`。两个变量同时缺失或留空时启动健康检查模式，只提供一个会报配置错误。答题和学习记录接口需要微信登录。

复制 `config.yml` 为 `config.local.yml`，在 `wechat.app_id` 填入小程序 AppID。微信登录地址、超时和令牌有效期也由 `wechat` 段配置。AppSecret 从环境变量注入。

```sh
export MYSQL_DSN='wood:your-password@tcp(127.0.0.1:3306)/wood_learn'
# 输入硅基流动密钥后按回车。输入内容不会回显。
read -rs SILICONFLOW_API_KEY
export SILICONFLOW_API_KEY
read -rs WECHAT_APP_SECRET
export WECHAT_APP_SECRET
go run ./cmd/server -config config.local.yml
```

| 配置字段 | 默认引用 | 用途 |
| --- | --- | --- |
| `database.dsn` | `MYSQL_DSN` | MySQL 驱动连接串，须包含数据库名 |
| `llm.api_key` | `SILICONFLOW_API_KEY` | 硅基流动 API Key |
| `wechat.app_secret` | `WECHAT_APP_SECRET` | 设置 `wechat.app_id` 时需同时注入 |
| `tavily.api_key` | `TAVILY_API_KEY` | 可选，Tavily 搜索和网页提取凭证 |
| `images.api_key` | `DASHSCOPE_IMAGE_API_KEY` | 可选，DashScope 文生图服务凭证 |
| `r2.access_key_id`、`r2.secret_access_key` | `APP_R2_ACCESS_KEY_ID`、`APP_R2_SECRET_ACCESS_KEY` | 可选，上传和读取私有题目配图的 R2 S3 API 凭证 |

`config.yml` 的 `llm` 段配置供应商、API 地址、模型和调用超时。默认用 Genkit 的 OpenAI 兼容插件连接硅基流动，模型为 `deepseek-ai/DeepSeek-V4.1-Flash`。出题任务和复盘任务各有 `90s` 的执行预算。

`tavily` 段配置联网开关、API 地址和检索预算，默认检索预算为 `8s`。任务通过 `webSearch` 或 `sourceUrls` 启用联网，检索时间计入出题任务的总预算。关闭 Tavily 或缺少密钥时，联网任务会按主题出题并返回降级提示。

`knowledge` 段配置每用户文档上限（默认 10 篇）、文档解析超时和 PDF 转文本命令。解析 PDF 需要运行环境提供 Poppler 的 `pdftotext`。TXT、Markdown 和 DOCX 在 Go 进程中解析。

使用配图时，在 `r2.account_id` 和 `r2.bucket` 填写 Cloudflare Account ID 和私有桶名称，凭证沿用 `project-template` 的 `APP_R2_ACCESS_KEY_ID` 和 `APP_R2_SECRET_ACCESS_KEY`。服务默认从 Account ID 推导 S3 端点，也可用 `r2.endpoint` 指定端点。`r2.key_prefix` 只影响新上传的对象，`r2.timeout` 控制单次存储请求的超时。[Cloudflare R2 Go SDK 配置](https://developers.cloudflare.com/r2/examples/aws/aws-sdk-go/)

`images` 段配置 DashScope 端点、模型、图片下载域名、超时、每日额度和并发数。配图有独立于出题的执行预算，客户端通过带登录令牌的配图接口访问 R2 中的私有对象。

从此前的 COS 配置切换时，将本地配置里的 `images.cos_bucket_url` 换成 `r2` 配置。如果已有需要保留的配图，将旧对象按原始对象键和 `Content-Type` 复制到目标 R2 桶。数据库已保存对象键，读取旧图片时会直接使用该键。

如果出现 `compile: version ... does not match go tool version ...`，且 `GOROOT` 指向另一套 Go 安装，可用 `env -u GOROOT go run ./cmd/server` 启动。

出题和复盘由进程内 worker 从 MySQL 领取。执行中的任务可在租约过期后重新领取。修改 `ent/schema` 后运行 `go generate ./ent` 更新生成代码。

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

自动验收使用一个独立的临时 MySQL 数据库。脚本启动实际服务和上游替身，包括配图用例的 DashScope 与 R2，并打印实际 HTTP 响应。运行会向测试库写入用户、文档和作答记录。

```sh
go build -o /tmp/wood-learn-server ./cmd/server
WOOD_TEST_MYSQL_DSN='wood:your-password@tcp(127.0.0.1:3306)/wood_learn_test' \
  python3 test/http/verify_quiz.py /tmp/wood-learn-server
WOOD_TEST_MYSQL_DSN='wood:your-password@tcp(127.0.0.1:3306)/wood_learn_test' \
  python3 test/http/verify_knowledge_images.py /tmp/wood-learn-server
```

使用真实供应商时，从小程序取得一次性登录 `code`，用 `user.http` 换取令牌，再重放 `quiz.http` 核对题量和评分。模型生成的反馈文字可以变化。
