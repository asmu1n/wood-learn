# Wood Learn Go 后端

从 `apps/backend` 运行，使用 Go 1.26.5 或更高版本。Viper 默认加载完整的 [config.yml](config.yml)，监听 `127.0.0.1:8080`。可用 `-config /path/to/config.yml` 指定另一份完整配置文件。

手机与开发机在同一局域网时，可在后端 `.env` 设置 `HTTP_ADDR=0.0.0.0:8080` 并启动服务。通过 `http://<开发机局域网 IP>:8080/health` 检查手机到后端的连接。`config.yml` 的 `${HTTP_ADDR:-127.0.0.1:8080}` 在变量未设置时使用本机监听地址。

出题和复盘的单实例并发上限默认各为 3。可在环境变量或 `.env` 中分别设置 `QUIZ_TASK_CONCURRENCY` 和 `QUIZ_REPORT_CONCURRENCY`，也可直接将 `config.yml` 的 `quiz.task_concurrency` 和 `quiz.report_concurrency` 写成正整数。重启后生效。配图并发按每份试卷计算，调整出题并发时请同时考虑生图服务的限额。

## 模块文档

从 [微信登录到查看闯关结果](docs/core-flow.md) 按执行顺序追踪前端、HTTP 接口、后台任务与数据库之间的调用。

| 模块 | 阅读入口 |
| --- | --- |
| 基础设施与配置 | [基础设施](internal/infra/README.md) 说明 PostgreSQL、事务、Genkit、微信、Tavily、百炼、R2 和文档解析的接入方式 |
| 数据库 | [表结构与字段说明](docs/database.md) 汇总 PostgreSQL 业务表、字段、索引与关联 |
| 测验应用 | [测验模块](internal/app/quiz/README.md) 说明出题、作答、复盘、配图与额度 |
| 知识库应用 | [知识库模块](internal/app/knowledge/README.md) 说明上传、解析、向量检索与删除 |
| 用户应用 | [用户模块](internal/app/user/README.md) 说明登录、会话、鉴权与资料 |
| 领域与仓储 | [领域模块](internal/module/README.md) 说明模型、仓储接口、数据库约束和事务边界，[仓储实现](internal/repo/) 按领域组织 |
| HTTP | [接口文档与验收](#http-验收) 提供请求契约和可运行的验收示例 |

[cmd/server](cmd/server/main.go) 负责组装客户端、仓储、应用服务与 HTTP 路由，并管理后台 worker 生命周期。

## 启动答题服务

准备一个安装了 pgvector 的 PostgreSQL 18 数据库。服务启动时启用 `vector` 扩展，并由 Ent 创建或更新所需的表。Genkit 在同一张物理表中写入和检索文档向量。数据库用户需要迁移和读写权限。使用托管服务时，可以先由管理员启用扩展。服务在监听前校验所有模块的配置与必填凭证，配置缺失或无效时退出。答题和学习记录接口需要微信登录。

本地可启动带 pgvector 的 PostgreSQL 容器。先在当前终端设置 `POSTGRES_PASSWORD`，再执行：

```sh
docker run -d --name wood-learn-postgres \
  -p 127.0.0.1:5432:5432 \
  -e POSTGRES_USER=wood -e POSTGRES_PASSWORD -e POSTGRES_DB=wood_learn \
  -v wood-learn-postgres-data:/var/lib/postgresql pgvector/pgvector:pg18
```

本地联调时，从 [环境变量模板](.env.example) 建立 `.env`，填入 PostgreSQL 连接串、硅基流动 API Key、微信 AppSecret、Tavily API Key、百炼 API Key 和 R2 凭证。连接串或密钥含 `#`、`$` 等字符时，用单引号包裹整个值。各依赖的必填配置和取值优先级见 [基础设施文档](internal/infra/README.md)。

```sh
if [ ! -f .env ]; then (umask 077; cp .env.example .env); fi
go run ./cmd/server
```

如果出现 `compile: version ... does not match go tool version ...`，且 `GOROOT` 指向另一套 Go 安装，可用 `env -u GOROOT go run ./cmd/server` 启动。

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

## 开发数据库重建

开发阶段遇到旧表结构时，使用空的开发数据库。服务启动时启用 pgvector，并由 Ent 按当前 schema 建表。清空旧表里的记录仍会保留旧表结构。
