# Wood Learn 前端

使用 Taro 4、Webpack 5 和 Tailwind CSS 4。微信小程序使用 React 18，H5 使用 Taro 的 Preact 10 兼容模式，业务组件共用 React API。使用 Node.js 22.18+ 的 22.x 版本，或 Node.js 24.11+。从本目录运行。

```sh
npm ci
npm run typecheck
npm run lint
npm test
npm run build:weapp
npm run build:h5
```

## 目录

`config/`、`src/app.config.ts`、`src/pages/` 和 `project.config.json` 遵循 Taro 约定。页面负责路由和组装，业务逻辑放在 `src/features/`，共享界面放在 `src/components/`，跨业务 Hooks 放在 `src/hooks/`，请求基础放在 `src/lib/api/`。

Tailwind 通过 `mini.webpackChain` 和 `h5.webpackChain` 接入，入口是 `src/app.css`。两端共用主题和类名，小程序构建转换为 WXSS。

## H5 构建与体积检查

H5 开发和生产构建都使用 Preact。修改渲染框架时需同步检查 `config/index.ts` 和 `babel.config.cjs`，开发热更新依赖 Prefresh。引入依赖 React DOM 内部实现的组件时，需分别验证 H5 和小程序。

生产构建会提取至少两个分包共用的模块，分包最小体积设为 10,000 字节。首页会并行请求多个公共文件。部署时应一起发布 `dist/h5` 下的 HTML、JS、CSS 和异步分包。文件名未包含内容哈希，请避免对同名文件设置不可变缓存。

运行 `npm run build:h5` 后，查看 Webpack 的 `Entrypoint app` 合计。首页还有异步资源，可在浏览器 Network 面板禁用缓存后重新加载首页，分别统计 JS 和 CSS 的资源大小与传输大小。检查跨页复用时再打开缓存并切换「闯关」与「我的」。

## 本地联调

1. 启动 [Go 后端](../backend/README.md)。后端完成配置校验后默认监听 `127.0.0.1:8080`，可访问 `/health` 检查连通性。
2. 小程序执行 `npm run build:weapp`，在微信开发者工具打开本目录。项目配置已指定 Wood Learn 的小程序 AppID，指向 `dist/weapp/`。用该小程序的管理员或开发者微信账号登录开发者工具。本地 HTTP 联调时，可在开发者工具的本地设置中临时关闭合法域名校验。发布环境使用自己的 HTTPS API 域名，并将它加入微信请求、上传和下载的合法域名配置。
3. H5 执行 `npm run dev:h5`，访问终端显示的地址。开发服务器把 `/api` 和 `/health` 代理给 Go 后端。部署 `dist/h5/` 时，站点也要同源转发这两条路径，页面深链接回退到 `index.html`。

本地可从 [前端环境模板](.env.example) 建立 `.env`，以 `WOOD_API_ORIGIN` 配置后端。该值只包含协议、主机和可选端口，会写入小程序产物，H5 用它作为开发代理目标。构建时显式设置的进程变量优先，例如 `WOOD_API_ORIGIN=https://api.example.com npm run build:weapp`。微信 AppSecret、数据库连接和模型密钥放在后端的 `.env` 或后端部署环境。

### 手机局域网预览

手机和开发机连接同一网络。在后端 `.env` 设置 `HTTP_ADDR=0.0.0.0:8080`，手机浏览器访问 `http://<开发机局域网 IP>:8080/health`。本机地址变化后更新前端配置并重新构建小程序。

- 微信小程序在前端 `.env` 设置 `WOOD_API_ORIGIN=http://<开发机局域网 IP>:8080`，执行 `npm run build:weapp` 后从微信开发者工具发起「真机调试」。若微信提示本地网络权限，请在手机系统设置中允许。
- H5 在前端 `.env` 设置 `WOOD_H5_HOST=0.0.0.0`，执行 `npm run dev:h5` 后在手机浏览器访问 `http://<开发机局域网 IP>:10086`。

## 第一批验证

- 打开「闯关」，页面请求 `/health`。启动后端时显示「后端服务已连接」。停止后端并重试，页面显示连接失败或 HTTP 错误。
- 切换到「我的」，进入「知识库」，验证页面跳转、原生返回和 TabBar。出题与复盘见下方联调步骤。
- JSON 请求和 multipart 上传使用同一响应解析器。HTTP 错误保留状态码、可解析的业务码和响应中的 `X-Request-ID`。文件下载单独检查 HTTP 状态。任务查询的 `data.status === 'failed'` 由对应业务处理。

## 第二批联调

微信小程序访问「我的」或开始出题时会尝试登录。会话按 `expiresAt` 恢复，同时收到的 `401` 共用一次重新登录。后端的 `wechat.app_id` 与小程序项目使用相同的 AppID，AppSecret 通过后端进程的 `WECHAT_APP_SECRET` 注入。当前 H5 沿用同一套答题页，联调使用后端替身签发的测试会话。浏览器用户登录方式待单独接入。

出题任务、作答历史、复盘和配图统一使用 `/api/quizzes`。前端请求入口在 [测验 API 客户端](src/features/quiz/api.ts) 和 [历史 API 客户端](src/features/history/api.ts)，接口契约见 [后端测验 API](../backend/docs/api/quiz.md)。

- 从「闯关」创建题目，进入答题页，覆盖单选、多选与判断。整卷提交前，界面仅记录选项和每题耗时。
- 第一次交卷前将本次答案、耗时和 UUID 幂等键保存到当前设备。交卷响应丢失时选「重试交卷」，重新打开同一任务也可恢复这次提交。「再答一次」会开始一轮新的作答。
- 复盘页立即展示提交返回的评分并查询学习建议。学习建议生成失败时仍能查看评分、逐题结果与经验值。详情恢复使用 `submissionId`。

## 第三批联调

在「我的」查看经验值、作答次数、答题统计和学习历史。资料编辑只提交发生变化的字段，清空输入并保存可清除头像或昵称。小程序通过 `POST /api/me` 更新资料，H5 使用 `PATCH /api/me`。头像使用后端可保存的 HTTP(S) URL。

学习历史每页加载 10 条，以作答 ID 打开详情。同一测验的不同提交可分别查看主题、题干、判分、解析和复盘。已记录的 `0` 毫秒会正常显示，缺少耗时的旧记录省略耗时显示。用第二个账号访问第一账号的详情地址时，后端返回 `404`，页面显示加载错误。

## 第四批联调

- 在「我的 → 知识库」上传一份 TXT、Markdown 或 DOCX，上传成功即显示原始文件名和切片数。索引就绪后停止轮询，自动重试耗尽时显示错误，可点击「重试索引」。每个文件上限 10 MiB。索引发布后，文档可在「闯关」中选为参考材料。
- 打开「为题目生成配图」后提交出题。答题和历史详情通过登录会话下载私有图片，展示后端返回的文档来源、网页来源和降级提示。配图失败时仍可作答，查询失败时可继续查询原出题任务。
- 「搜索网络资料」和「指定网页」可分别使用。指定网页每次最多 3 条公开 HTTP(S) 链接。真实供应商的联调配置见 [后端文档](../backend/README.md)。
