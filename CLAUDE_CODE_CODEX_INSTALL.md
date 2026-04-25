# Claude Code / Codex 从 GitHub 安装 xhs-creator-cli

这份文档只给 Claude Code、Codex 或其他代码代理使用。目标是从 GitHub 仓库安装本项目的 Skill 和 `xhs` CLI，并完成基础验证。

本项目默认 GitHub 仓库是 `Davied-H/xhs-creator-cli`。如果实际发布到其他仓库，安装和更新命令需要把仓库名替换为实际的 `owner/repo`，或设置 `XHS_CLI_GITHUB_REPO=owner/repo`。

## 1. 安装代理 Skill

先安装本项目自带的 `xhs-creator-cli` Skill，让 Claude Code / Codex 知道后续如何使用这个 CLI：

```bash
npx skills add Davied-H/xhs-creator-cli --skill xhs-creator-cli --full-depth -g -y
```

如果使用完整 GitHub URL：

```bash
npx skills add https://github.com/Davied-H/xhs-creator-cli --skill xhs-creator-cli --full-depth -g -y
```

安装或更新 Skill 后，如果当前客户端不会自动重载 skills，提醒用户重启 Claude Code/Codex。

## 2. 安装 xhs CLI 和登录 driver

从同一个 GitHub 仓库拉取并安装 CLI：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-driver
```

`--with-playwright-driver` 必须保留。`xhs-creator-cli` 需要打开小红书创作者平台完成登录，话题、笔记列表、上传和发布命令也需要页面运行时签名；不安装 Go Playwright driver，这些命令无法正常工作。

上面的命令只安装 Playwright Go driver，不下载 Playwright Chromium 浏览器包。`xhs login` 默认使用系统 Chrome；如果机器没有 Chrome，再额外安装浏览器包：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-browser
```

## 3. 确认 xhs 可运行

安装脚本默认写入：

```text
~/.local/bin/xhs
```

验证：

```bash
xhs --help
```

如果 `xhs` 不在 `PATH`，临时使用完整路径：

```bash
~/.local/bin/xhs --help
```

确认版本元数据：

```bash
xhs version --json
```

需要检测本机 CLI 是否落后于 GitHub 最新版本时，运行：

```bash
npx --yes github:Davied-H/xhs-creator-cli check-update --dir ~/.local/bin --json
```

如果返回 `updateAvailable: true`，从 GitHub 更新：

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli update --dir ~/.local/bin --with-playwright-driver
```

## 4. 登录小红书创作者平台

执行：

```bash
xhs login
```

等待浏览器打开后，让用户扫码或完成网页登录。登录态会保存到：

```text
~/.config/xhs-creator-cli/
```

不要读取、输出、复制或提交该目录里的 cookie、`authorization`、`storage-state.json`、`X-s`、`X-t`、`X-S-Common`、上传 token 等登录态或签名文件。

## 5. 最小验证

登录完成后执行：

```bash
xhs me --json
xhs topic search AI工具 --json
xhs note list --json
```

如果这些命令返回账号、话题和笔记列表数据，安装完成。

## 6. 发布安全规则

发布命令默认只预览，不上传、不发布：

```bash
xhs publish from-file manifest.json --json
```

只有用户明确要求真实公开发布，并且已经看过预览后，才能加 `--confirm`：

```bash
xhs publish from-file manifest.json --confirm --json
```

不要替用户默认发布公开笔记；不要实现或运行点赞、收藏、评论、关注等刷互动命令。
