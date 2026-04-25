# AGENTS.md

本文件给 Codex、Claude Code 等代码代理使用。README 面向 CLI 使用者和开发者；代理交接、接口复验和安全边界放在这里。

## 工作入口

接手本项目时按顺序阅读：

1. `README.md`：了解当前 CLI 能力、安装方式、使用方式和开发命令。
2. `CLAUDE_CODE_CODEX_INSTALL.md`：需要从 GitHub 安装或更新时先读。
3. `docs/xhs-signed-api-stability.md`：了解已验证的小红书签名接口、上传链路和发布边界。
4. `docs/xhs-api-exploration.md`：了解历史 API 探索记录和接口形态。
5. `docs/xhs-cli-plan.md`：了解 CLI 命令设计和后续阶段。
6. `scripts/xhs-signed-api-probe.mjs`、`scripts/xhs-explore-publish-api.mjs`：需要复验接口时再读脚本细节。

## 当前状态

- Go module 已生成，命令名为 `xhs`。
- 第一版命令已实现：`login`、`me`、`topic search`、`topic suggest`、`note list`、`upload image`、`publish image`、`publish from-file`、`version`。
- 主要实现目录：
  - `cmd/xhs/`
  - `internal/config/`
  - `internal/login/`
  - `internal/signature/`
  - `internal/xhs/`
  - `internal/output/`
- Node 脚本仍保留，用于登录态探索、签名 API 复验、发布页抓包和安装。

## 实现约定

- Go CLI 使用 `cobra` 管命令结构。
- HTTP 请求使用标准库 `net/http`、`cookiejar` 和 `encoding/json`。
- 默认配置目录解析顺序：`--config-dir` > `XHS_CONFIG_DIR` > `~/.config/xhs-creator-cli`。
- 正式登录态保存在 `~/.config/xhs-creator-cli/`；开发环境下如果正式配置目录没有登录态，可兼容读取项目内 `.xhs/session/storage-state.json`。
- `internal/signature` 负责短暂启动 Go Playwright、加载创作者发布页并调用 `window._webmsxyw(path, body)` 生成 `X-s` 和 `X-t`。
- `internal/xhs` 负责账号、话题、笔记列表、图片上传、发布 API client 和响应脱敏。
- `internal/output` 统一 JSON/table 输出。
- 发布命令默认只做校验和预览；只有用户明确要求真实发布时才能加 `--confirm`。

## 接口复验

小红书创作者平台 Web API 不稳定。新增接口、接口报错或准备调整发布链路前，优先运行只读或低风险复验：

```bash
npm run probe:signed -- --config-dir .xhs --rounds 3
```

需要验证图片上传链路时：

```bash
npm run probe:signed -- --config-dir .xhs --rounds 3 --upload
```

需要观察发布页真实请求时：

```bash
XHS_TEST_IMAGE=/absolute/path/cover.png npm run explore:publish
```

探索输出位于配置目录下的 `explore/`，可以辅助判断接口形态，但不要把敏感字段写进仓库文档、日志或测试快照。

## 验证命令

基础验证：

```bash
go test ./...
go build -o /tmp/xhs ./cmd/xhs
node scripts/xhs-install.mjs install --dir /tmp/xhs-bin --name xhs --with-playwright-driver
```

只读端到端验证需要先登录：

```bash
go run ./cmd/xhs me --json
go run ./cmd/xhs topic search AI工具 --json
go run ./cmd/xhs note list --json
```

发布验证必须先预览：

```bash
go run ./cmd/xhs publish from-file manifest.json --json
```

只有用户明确确认真实公开发布后，才能运行：

```bash
go run ./cmd/xhs publish from-file manifest.json --confirm --json
```

## 安全边界

- 不提交 `.xhs/`、`~/.config/xhs-creator-cli/` 或任何真实登录态。
- 不把真实 cookie、`authorization`、`X-s`、`X-t`、`X-S-Common`、上传 token、ROS 上传授权写入 README、docs、测试快照或日志。
- JSON 输出不得包含上传 token、签名头和 cookie。
- 正式发布必须有确认机制，不能默认发公开笔记。
- 批量发布必须有速率限制和逐条确认或白名单机制。
- 不实现点赞、收藏、评论、关注等刷互动能力。
- 不绕过验证码，不规避平台风控。
