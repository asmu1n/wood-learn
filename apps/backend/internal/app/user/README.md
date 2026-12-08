# 用户应用模块

用户模块负责微信登录、会话校验和个人资料。HTTP 契约见 [用户与学习记录 API](../../../docs/api/users.md)，实现入口在 [service.go](service.go)。

## 登录和鉴权

1. `Service.Login` 校验小程序传入的一次性 code，通过 [微信客户端](../../infra/wechat/client.go) 调用 `code2Session`。
2. [用户仓储](../../module/user/repo/user.go) 用 AppID 与 OpenID 的组合确认账号。同一小程序内的同一微信身份复用已有用户，首次登录时创建用户。
3. 应用服务签发随机令牌，将令牌哈希及过期时间写入会话表，向客户端返回原始令牌。默认有效期由 `wechat.session_ttl` 配置。
4. 需要登录的路由由各模块在注册时挂载鉴权。[鉴权中间件](../../httpapi/middleware/auth.go) 读取 Bearer 令牌。`Service.Authenticate` 查找未过期会话，中间件把用户 ID 交给后续 handler，用于限定测验、资料和文档的访问范围。

无效或已使用的登录 code 返回未登录错误，微信服务不可用时返回服务不可用。会话过期后需要重新登录。

## 个人资料与统计

`Service.UpdateProfile` 分别校验昵称与头像，只更新请求提供的字段。空字符串可以清空相应值。用户仓储查询档案时从已保存的作答记录汇总经验值、提交次数、正确题数、题目总数和平均正确率。测验判分与经验值计算见 [测验应用模块](../quiz/README.md)。
