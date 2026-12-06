# 提交规范

提交采用 [Angular 的消息格式](https://github.com/angular/angular/blob/main/contributing-docs/commit-message-guidelines.md)，首行写作 `<type>(<scope>): <summary>`。摘要使用英文祈使句，以小写开头，末尾省略句号。

- Go 服务、后端接口和相关测试使用 `backend`，例如 `feat(backend): implement the quiz workflow`。
- 前端应用、界面和相关测试使用 `frontend`，例如 `fix(frontend): handle failed quiz tasks`。
- 两端可独立交付的改动分别提交。仓库级变更可省略 scope。

除 `docs` 提交外，在首行后空一行写正文，用至少 20 个字符说明变更动机。必要时在末尾记录破坏性变更或关联议题。
