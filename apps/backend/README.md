# Wood Learn Go 后端

从 `apps/backend` 运行，使用 Go 1.26.5 或更高版本。服务默认读取 [config.yml](config.yml)，默认监听 `127.0.0.1:8080`。可用 `-config /path/to/config.yml` 加载另一份配置，或用 `HTTP_ADDR` 覆盖监听地址。

## 启动答题服务

准备一个 MySQL 8.4 数据库。服务启动时由 Ent 创建答题所需的表，配置的用户需要该库的建表和读写权限。`MYSQL_DSN` 和 `SILICONFLOW_API_KEY` 同时留空时启动健康检查模式，同时提供后启用答题接口。

```sh
export MYSQL_DSN='wood:your-password@tcp(127.0.0.1:3306)/wood_learn'
# 输入硅基流动密钥后按回车。输入内容不会回显。
read -rs SILICONFLOW_API_KEY
export SILICONFLOW_API_KEY
go run ./cmd/server
```

| 环境变量 | 用途 |
| --- | --- |
| `MYSQL_DSN` | MySQL 驱动连接串，须包含数据库名 |
| `SILICONFLOW_API_KEY` | 硅基流动 API Key，由进程环境注入 |

`config.yml` 的 `llm` 段配置供应商、API 地址、模型和调用超时。默认用 Genkit 的 OpenAI 兼容插件连接硅基流动，模型为 `deepseek-ai/DeepSeek-V4.1-Flash`，出题和复盘的单次调用超时均为 `90s`。

如果出现 `compile: version ... does not match go tool version ...`，且 `GOROOT` 指向另一套 Go 安装，可用 `env -u GOROOT go run ./cmd/server` 启动。

出题和复盘由进程内 worker 从 MySQL 领取。执行中的任务可在租约过期后重新领取。修改 `ent/schema` 后运行 `go generate ./ent` 更新生成代码。

## HTTP 验收

- 进程检查及路由错误见 [health.http](test/http/health.http)。
- 答题接口、状态和错误码见 [API 契约](docs/api/quiz.md)，可用 [quiz.http](test/http/quiz.http) 发送请求。

自动验收使用一个独立的临时 MySQL 数据库。脚本启动实际服务和本地 OpenAI 兼容响应替身，经过 Echo、Ent 和 Genkit 完成断言，并打印实际 HTTP 响应。运行会向测试库写入测验和作答记录。

```sh
go build -o /tmp/wood-learn-server ./cmd/server
WOOD_TEST_MYSQL_DSN='wood:your-password@tcp(127.0.0.1:3306)/wood_learn_test' \
  python3 test/http/verify_quiz.py /tmp/wood-learn-server
```

使用真实供应商时，启动服务后重放 `quiz.http`，核对返回题量、选项与答案的对应关系，以及复盘响应中的评分。模型生成的反馈文字可以变化。
