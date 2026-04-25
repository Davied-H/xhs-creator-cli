---
name: xhs-creator-cli
description: Use this skill when Claude Code, Codex, or another coding agent needs to install, configure, validate, or operate the xhs-creator-cli Xiaohongshu creator platform command-line tool; when the user asks to publish Xiaohongshu image notes through the CLI; or when the user asks to install this skill with npx skills.
---

# xhs-creator-cli

Use `xhs-creator-cli` to work with a user's Xiaohongshu creator account from the terminal. The CLI is implemented in Go and exposes a binary named `xhs`.

## Install

First check whether `xhs` already exists:

```bash
command -v xhs && xhs --help
```

If installing from the published GitHub repository, use:

```bash
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-driver
```

The published GitHub repository is `Davied-H/xhs-creator-cli`.

If working inside the `xhs-creator-cli` repository, install from the local package:

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx . install --dir ~/.local/bin --with-playwright-driver
```

If the package has also been published to npm, install remotely:

```bash
npx xhs-creator-cli@latest install --dir ~/.local/bin --with-playwright-driver
```

If Chrome is unavailable, install the bundled Playwright Chromium browser:

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx . install --dir ~/.local/bin --with-playwright-browser
```

If `~/.local/bin` is not on `PATH`, either add it for the user or run the installed binary by absolute path.

Keep `--with-playwright-driver` in the install command. The Go Playwright driver is required because `xhs login` opens Xiaohongshu Creator Platform in Chrome, and signed API commands use the creator page runtime.

Check whether the local CLI is behind GitHub `main`:

```bash
npx --yes github:Davied-H/xhs-creator-cli check-update --dir ~/.local/bin --json
```

Update from GitHub:

```bash
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli update --dir ~/.local/bin --with-playwright-driver
```

## Login

Run:

```bash
xhs login
```

Login state is stored under:

```text
~/.config/xhs-creator-cli/
```

Never print, copy, summarize, or commit cookies, `storage-state.json`, `authorization`, `X-s`, `X-t`, `X-S-Common`, upload tokens, or `.xhs/`.

## Common Commands

```bash
xhs me --json
xhs topic search AI工具 --json
xhs note list --json
xhs upload image /absolute/path/card.png --json
```

Publishing defaults to preview only:

```bash
xhs publish image --title "标题" --content "正文" --image /absolute/path/card.png --topic "AI Agent"
```

Only use `--confirm` when the user explicitly asks to publish a real note:

```bash
xhs publish image --title "标题" --content "正文" --image /absolute/path/card.png --topic "AI Agent" --confirm --json
```

Manifest publishing:

```bash
xhs publish from-file manifest.json --confirm --json
```

## Agent Workflow

1. Install or locate `xhs`.
2. Run `xhs --help` and `xhs version --json` to confirm the binary works.
3. If login is missing, run `xhs login` and wait for the user to complete browser login.
4. Prefer `--json` for automation.
5. For publishing, first run without `--confirm` and inspect the preview.
6. Add `--confirm` only after explicit user approval for a real public post.
7. If signed commands fail, run read-only exploration before changing code.

## Development and Validation

Inside the repository:

```bash
go test ./...
go build -o /tmp/xhs ./cmd/xhs
node scripts/xhs-install.mjs install --dir /tmp/xhs-bin --name xhs --with-playwright-driver
```

Read-only checks after login:

```bash
go run ./cmd/xhs me --json
go run ./cmd/xhs topic search AI工具 --json
go run ./cmd/xhs note list --json
```

## npx skills Installation

If the user wants to install this skill itself, use the skills tool against the GitHub repository. This installs the agent skill only; it does not install the `xhs` CLI binary:

```bash
npx skills add Davied-H/xhs-creator-cli --skill xhs-creator-cli --full-depth -g -y
```

For a full GitHub-based setup, install the skill first, then install the CLI:

```bash
npx skills add Davied-H/xhs-creator-cli --skill xhs-creator-cli --full-depth -g -y
PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright \
GOPROXY=https://goproxy.cn,direct \
npx --yes github:Davied-H/xhs-creator-cli install --dir ~/.local/bin --with-playwright-driver
```

For local testing from this repository:

```bash
npx skills add . --skill xhs-creator-cli --full-depth --copy -y
```

After installing or updating a skill, tell the user to restart Claude Code/Codex if their client requires restart to reload skills.

## Safety

- Do not expose login state, signatures, upload tokens, or raw API dumps.
- Do not commit `.xhs/`, `~/.config/xhs-creator-cli/`, or generated login files.
- `publish` without `--confirm` does not upload or publish.
- The first version only supports public image notes.
