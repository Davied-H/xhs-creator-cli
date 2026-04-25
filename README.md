# xhs-creator-cli

`xhs-creator-cli` 是一个面向个人创作者和 Agent 的小红书创作者平台命令行工具。项目参考 `/Users/dong/Desktop/ncm-cli` 的结构：Go/Cobra 提供正式 CLI，现有 Playwright + `.mjs` 脚本继续作为登录探索、接口复验和抓包工具。

二进制名：`xhs`

如果要让 Claude Code 或 Codex 代为快速安装，请把下面这段任务发给它：

```text
请自动安装 xhs-creator-cli。先访问并阅读安装文档：
https://github.com/Davied-H/xhs-creator-cli/blob/main/CLAUDE_CODE_CODEX_INSTALL.md
如果这个 URL 暂时不可访问，就读取当前仓库里的 `CLAUDE_CODE_CODEX_INSTALL.md`。

按文档步骤执行安装：安装或更新 xhs-creator-cli Skill，安装 xhs CLI 和必需的 Playwright driver，运行 `xhs --help` 与 `xhs version --json` 验证，并用 GitHub `check-update` 检测是否需要更新。需要登录时执行 `xhs login`，并等待我扫码或完成网页登录。不要输出或提交任何 cookie、authorization、storage-state.json、X-s、X-t、X-S-Common、上传 token 等登录态或签名文件。正式发布笔记前必须先给我看预览并等待我明确确认。
```

本仓库包含代理 Skill：`skills/xhs-creator-cli/SKILL.md`。发布到 GitHub 后，可用下面的方式安装到 Claude Code/Codex：

```bash
npx skills add Davied-H/xhs-creator-cli --skill xhs-creator-cli --full-depth -g -y
```

## 已实现功能

账号与登录：

- `xhs login`：打开小红书创作者平台登录，保存本地登录态。
- `xhs me`：查看当前创作者账号，支持 `--json`。

话题、笔记和上传：

- `xhs topic search`：搜索话题，返回话题 id、名称和浏览量摘要。
- `xhs topic suggest`：上传图片后基于标题、正文和素材获取推荐话题。
- `xhs note list`：读取已发布笔记列表。
- `xhs upload image`：上传图片并返回 `spectrum/<file-id>`。

发布：

- `xhs publish image`：发布图文笔记。
- `xhs publish from-file`：从 manifest JSON 发布。
- 不带 `--confirm` 时只校验并输出预览，不上传、不发布。
- 带 `--confirm` 时会真实上传图片并发布公开图文笔记。

命令速查：

```bash
xhs login [--headless]
xhs me [--json]
xhs topic search <keyword> [--title <title>] [--content <text>] [--limit 20] [--json]
xhs topic suggest --title <title> --content <text> --image <path>... [--json]
xhs note list [--page 0] [--json]
xhs upload image <path>... [--json]
xhs publish image --title <title> --content <text> --image <path>... [--topic <name>...] [--topic-id <id:name>...] [--confirm] [--json]
xhs publish from-file <manifest.json> [--confirm] [--json]
xhs version [--json]
```

全局参数：

```bash
--config-dir <path>   配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli
--timeout <duration>  请求超时时间，默认 30s
```

## 安装与构建

环境要求：

- Go 1.24+
- Chrome，供 `xhs login` 和签名运行时加载创作者页面
- Go Playwright driver。默认使用系统 Chrome，不会下载 Playwright Chromium 浏览器包

发布到 GitHub 后，推荐直接从 GitHub 安装 CLI 和必需的 Playwright driver：

```bash
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-driver
```

国内网络环境推荐显式使用镜像：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-driver
```

在仓库目录内开发时，可以用本地 `npx` 安装：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx . install --dir ~/.local/bin --with-playwright-driver
```

如果将来发布到 npm，也可以远程安装：

```bash
npx xhs-creator-cli@latest install --dir ~/.local/bin --with-playwright-driver
```

安装器会编译 Go CLI，并把二进制写入指定目录，默认是 `~/.local/bin/xhs`。`xhs login`、话题、笔记列表、图片上传和发布命令依赖 Go Playwright driver，安装命令应保留 `--with-playwright-driver`。

检查本机 CLI 是否落后于 GitHub `main` 最新版本：

```bash
npx --yes github:Davied-H/xhs-creator-cli check-update --dir ~/.local/bin --json
```

从 GitHub 拉取最新源码并更新本机 CLI：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli update --dir ~/.local/bin --with-playwright-driver
```

也可以单独安装 Playwright driver：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5700.1 --version
```

上面的命令只会准备 Go Playwright driver 并输出版本，不会下载 Chromium。如果机器没有 Chrome，可以额外安装 Playwright Chromium：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5700.1 install chromium
```

或在安装 CLI 时一并安装：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-browser
```

不安装，直接从源码运行：

```bash
go run ./cmd/xhs me
```

构建二进制：

```bash
go build -o bin/xhs ./cmd/xhs
```

## 登录态与配置目录

配置目录解析顺序：

```text
--config-dir > XHS_CONFIG_DIR > ~/.config/xhs-creator-cli
```

登录态默认保存到：

```text
~/.config/xhs-creator-cli/chrome-profile
~/.config/xhs-creator-cli/session/storage-state.json
~/.config/xhs-creator-cli/session/user.json
```

开发时如果正式配置目录没有登录态，CLI 会兼容读取项目内：

```text
.xhs/session/storage-state.json
```

这些文件包含真实登录态，不要提交或分享。

## 发布 Manifest

```json
{
  "title": "标题",
  "content": "正文",
  "images": ["/absolute/path/image.png"],
  "topics": ["AI Agent"],
  "topicIds": [{ "id": "topic-id", "name": "AI Agent" }],
  "visibility": "public",
  "copyable": true
}
```

先预览：

```bash
xhs publish from-file manifest.json --json
```

确认真实发布：

```bash
xhs publish from-file manifest.json --confirm --json
```

首版限制：

- 只支持公开图文笔记。
- 不支持私密、定时、评论关闭、合集、共创和视频发布。
- `--topic <name>` 必须精确匹配搜索结果；如果无法精确匹配，命令会返回候选话题并停止。

## 签名策略

当前已验证小红书创作者平台的部分接口需要页面运行时签名。CLI 的短期策略是：

- `me` 使用裸 cookie 直连。
- `topic search`、`topic suggest`、`note list`、`upload image`、`publish image` 会短暂启动 Go Playwright，加载创作者发布页并调用 `window._webmsxyw(path, body)` 生成 `X-s`、`X-t`。
- API client 只接收签名结果，不输出签名头。

## 探索脚本

现有 Node 脚本仍保留为探索和回归验证工具：

```bash
npm run login
npm run probe:api
npm run probe:signed
npm run explore:publish
npm run validate:common
```

探索输出默认保存到 `~/.config/xhs-creator-cli/explore/` 或显式 `--config-dir` 下的 `explore/`，不要提交或分享。

## 开发验证

```bash
go test ./...
go build -o /tmp/xhs ./cmd/xhs
node scripts/xhs-install.mjs install --dir /tmp/xhs-bin --name xhs --with-playwright-driver
```

登录后只读验证：

```bash
go run ./cmd/xhs me --json
go run ./cmd/xhs topic search AI工具 --json
go run ./cmd/xhs note list --json
```

## 安全边界

- 不提交 `.xhs/`、`~/.config/xhs-creator-cli/`、cookie、`authorization`、`X-s`、`X-t`、`X-S-Common`、上传 token。
- JSON 输出不包含上传 token、签名头和 cookie。
- 正式发布必须显式传 `--confirm`。
- 不做批量灌水、刷互动、绕过验证码或规避平台风控。
