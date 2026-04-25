# 小红书创作者 CLI 规划

## 目标

做一个面向个人创作者和 Agent 的小红书创作者平台命令行工具，优先支持登录态管理、账号校验、图文发布、话题搜索/推荐和发布结果查询。整体思路参考 `ncm-cli`：Go/Cobra 提供正式 CLI；Playwright 继续用于登录辅助、抓包、字段复验，并在首版中短期承担签名运行时。

当前首版已生成：

- `cmd/xhs/`：Cobra 命令入口，二进制名 `xhs`。
- `internal/config/`：配置目录、登录态和 cookie 处理。
- `internal/login/`：Go Playwright 登录流程。
- `internal/signature/`：加载创作者页面并调用 `window._webmsxyw(path, body)`。
- `internal/xhs/`：账号、话题、笔记列表、图片上传和发布 API client。
- `internal/output/`：JSON/table 输出。

与普通网页自动化不同，本项目目标是给 Agent 一个稳定工具层：

- Agent 可以准备标题、正文、图片、话题。
- CLI 负责复用本机登录态、上传素材、补全话题 id、保存草稿或发布。
- 发布前提供结构化预览和显式确认。
- 后续扩展数据看板、笔记表现分析和运营复盘。

## 当前调研结论

本轮使用 Playwright + `.mjs` 脚本验证：

- `npm run login` 可保存小红书创作者平台登录态。
- `npm run probe:api` 用保存的登录态做 Node 直连 API 探测，判断哪些接口可直接进入 CLI。
- `npm run explore:publish` 可抓取发布页网络请求。
- 图文发布最终接口已确认：`POST https://edith.xiaohongshu.com/web_api/sns/v2/note`。
- 图片上传链路已确认：先取 `uploadTempPermits[]`，再上传到 ROS 域名，最终发布 payload 引用 `spectrum/<file-id>`。
- 话题搜索和推荐接口已确认，可用于把 `#话题` 文本补全成 `hash_tag[]`。
- 发布相关请求依赖 `authorization`、`x-s`、`x-t`、`x-s-common` 等页面运行时签名。

关键设计取舍：

- `me` 不需要签名，直接使用 cookie。
- 签名接口短期复用 Go Playwright 加载页面运行时，调用 `window._webmsxyw(path, body)` 生成 `X-s/X-t`。
- API client 不输出 cookie、签名头或上传 token。
- CLI 对外仍提供稳定命令和 JSON 输出，让 Agent 不需要关心页面细节。

## 命令设计

建议命令名先用 `xhs`：

```text
xhs login
xhs me [--json]
xhs topic search <keyword> [--limit 20] [--json]
xhs topic suggest --title <title> --content <text> --image <path> [--json]
xhs upload image <path>... [--json]
xhs publish image --title <title> --content <text> --image <path>... [--topic <topic>...] [--topic-id <id:name>...] [--confirm] [--json]
xhs publish from-file <manifest.json> [--confirm] [--json]
xhs note list [--limit 20] [--json]
```

第一阶段 MVP：

1. `login`：打开创作者平台登录页，等待扫码/网页登录，保存登录态。
2. `me`：调用账号接口校验登录态，输出账号昵称、角色和权限摘要。
3. `topic search`：搜索话题，返回 id、名称、浏览量。
4. `upload image`：上传图片并返回 `spectrum/<file-id>`。
5. `publish image`：默认只预览；显式 `--confirm` 后正式发布。

第二阶段：

1. `topic suggest`：基于标题、正文和图片 file id 获取推荐话题。
2. `publish from-file`：支持 Agent 生成 manifest 后交给 CLI 发布。
3. `note list/show`：读取笔记列表和单篇详情。
4. `stats overview/note`：获取账号数据和单篇笔记数据。
5. `draft list/show/delete`：草稿管理。

第三阶段：

1. 定时发布字段复验与命令支持。
2. 视频发布。
3. 合集、共创、评论权限、可见性等高级发布选项。
4. 运营日报/周报导出。
5. Agent Skill：让 Claude Code / Codex 直接使用 CLI 完成“准备素材 -> 生成草稿 -> 等用户确认发布 -> 拉取数据复盘”。

## 技术方案

推荐继续使用 Go 实现最终 CLI，配套 `.mjs` 探索脚本：

- Go + `cobra` 管命令结构。
- Go `net/http` API client 负责账号、上传授权、素材上传、话题、发布和管理接口。
- 签名/鉴权单独放在 `internal/xhs/auth` 或 `internal/xhs/signature`，不要散落在命令层。
- Playwright 只负责登录辅助、抓包探索、字段复验和非运行时回归验证。
- 默认配置目录解析顺序：`--config-dir` > `XHS_CONFIG_DIR` > `~/.config/xhs-creator-cli`。
- `~/.config/xhs-creator-cli` 保存正式登录态；开发环境可通过 `--config-dir .xhs` 兼容项目内隔离。
- `internal/config` 负责路径和敏感文件权限。
- `internal/session` 负责读取 cookie、localStorage 派生信息和 token。
- `internal/xhs` 封装 API 调用、DTO 和响应脱敏。
- `internal/output` 统一 JSON/table 输出。
- `scripts/xhs-login.mjs`、`scripts/xhs-api-probe.mjs`、`scripts/xhs-explore-publish-api.mjs` 和 `scripts/xhs-validate-common.mjs` 保留为探索/验证工具，不进入最终 CLI 运行路径。

建议项目结构：

```text
cmd/xhs/
internal/config/
internal/session/
internal/xhs/
internal/xhs/auth/
internal/output/
scripts/xhs-login.mjs
scripts/xhs-api-probe.mjs
scripts/xhs-explore-publish-api.mjs
docs/xhs-api-exploration.md
docs/xhs-cli-plan.md
skills/xhs-creator-cli/SKILL.md
```

## 发布 Manifest

给 Agent 使用时，推荐先支持文件输入：

```json
{
  "title": "标题",
  "content": "正文",
  "images": ["/absolute/path/cover.png"],
  "topics": ["AI Agent", "效率工具"],
  "visibility": "public",
  "commentPermission": "all",
  "copyable": true
}
```

CLI 行为：

1. 校验图片存在、格式、数量。
2. 上传图片获取 `file_ids`。
3. 搜索/补全 topics。
4. 生成最终 payload 预览。
5. 默认保存草稿；正式发布必须 `--confirm`。
6. 输出 `note_id`、`share_link`、发布时间和原始响应摘要。

## 安全边界

- 不提交 `.xhs/`、`~/.config/xhs-creator-cli/` 或任何真实登录态。
- 不输出或保存真实 cookie、authorization、`x-s`、`x-t`、`x-s-common`、上传 token。
- 正式发布必须有确认机制，不能默认发公开笔记。
- 批量发布必须有速率限制和逐条确认/白名单机制。
- 不实现点赞、收藏、评论、关注等刷互动能力。
- 不绕过验证码，不规避平台风控。
- 调研阶段所有写操作优先保存草稿；需要正式发布时由用户在浏览器中手动点击或用 `--confirm` 明确触发。

## 后续复验清单

1. 提高探索脚本对 `POST /web_api/sns/v2/note` 的 payload schema 记录能力，补全 `image_info` 结构。
2. 单独验证保存草稿接口和正式发布接口是否一致。
3. 验证多图发布字段。
4. 验证定时发布字段。
5. 验证删除草稿、编辑草稿、读取草稿列表。
6. 验证发布后读取笔记详情和数据表现接口。
7. 把页面内 `fetch` 调用封装成稳定 helper，减少 UI 选择器依赖。
