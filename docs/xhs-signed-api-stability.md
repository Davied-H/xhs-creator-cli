# 小红书创作者平台签名 API 稳定性验证

验证日期：2026-04-25

本记录用于替代一次性 JSON 抓包结论，沉淀当前可复跑的 API 验证结果。文档只记录接口形态、签名边界、状态码和脱敏摘要，不记录 cookie、`authorization`、`X-s`、`X-t`、`X-S-Common`、上传 token 或真实素材 URL。

## 验证范围

本轮验证目标：

- 找到发布页请求签名的运行时入口。
- 判断请求过程中是“请求签名”还是“请求体加密”。
- 验证 API 直连是否能稳定跑通。
- 验证图片上传授权和 ROS PUT 上传是否能脱离页面 UI 执行。

本轮没有点击真实发布按钮，也没有发送有效发布 payload。

## 可复跑脚本

新增脚本：

```bash
npm run probe:signed -- --config-dir .xhs --rounds 3 --upload
```

行为：

- 使用 `.xhs/chrome-profile` 打开创作者发布页，加载页面签名运行时。
- 等待 `window._webmsxyw` 可用。
- 在浏览器运行时生成 `X-s` 和 `X-t`。
- 使用 Node `fetch` 直连接口，带 cookie 和签名头。
- 可选执行一次图片 ROS PUT 上传验证，不发布笔记。

脚本输出仍会保存一份机读 JSON 到 `.xhs/explore/`，但本文档是面向工程判断的结论记录。

## 运行时签名线索

发布页加载后，签名相关脚本和对象如下：

| 项 | 结论 |
| --- | --- |
| 主签名初始化脚本 | `fe-static.xhscdn.com/formula-static/ugc/public/resource/js/library-launcher.b63a35b9.js` |
| 请求库 | `library-axios.6474697b.js` |
| 动态签名脚本 | `fe-static.xhscdn.com/as/v1/f218/a15/public/04b29480233f4def5c875875b6bdc3b1.js` |
| token 辅助脚本 | `fe-static.xhscdn.com/as/v1/3e44/public/bf7d4e32677698655a5cadc581fd09b3.js` |
| 运行时签名入口 | `window._webmsxyw(pathWithQuery, body)` |
| 本轮签名版本 | `signVersion=1` |
| 本轮 common 版本 | `desVersion=2` |

`localStorage.sdt_source_storage_key` 中包含：

- `signVersion`
- `desVersion`
- `signUrl`
- `xhsTokenUrl`
- `reportUrl`
- `commonPatch[]`

其中 `commonPatch[]` 包含 `/web_api/sns/v2/note`，说明发布接口属于需要签名 common patch 的接口。

## 是否加密

本轮判断：请求体没有整体加密。

证据：

- 话题搜索 body 仍是明文 JSON。
- 发布接口 body 顶层仍是 `common`、`image_info`、`video_info`。
- 图片上传是原始 PNG/JPEG 二进制 PUT 到 ROS。
- 失败和成功的差异主要来自请求头是否带签名。

实际存在的是请求签名和环境指纹：

- `X-s`：核心签名，和 path/query/body 有关。
- `X-t`：签名时间戳。
- `X-S-Common`：页面真实请求会带，包含 fingerprint/common 环境信息；本轮验证的只读接口和上传授权不是最小必需。
- `authorization`：页面真实请求有时会带；本轮最小验证中不是必需项。

最小可跑通组合：

```text
Cookie + X-s + X-t
```

## API 稳定性结果

对照组：只带 cookie 的 Node 直连请求。

| 接口 | 裸 cookie 直连 | 签名直连 | 本轮结果 |
| --- | ---: | ---: | --- |
| `GET /api/galaxy/user/info` | 200 | 不需要签名 | 账号校验可直接实现 |
| `GET /api/media/v1/upload/creator/permit?...scene=image...` | 406 | 3/3 为 200 | 每轮返回 2 个上传授权 |
| `GET /api/galaxy/v2/creator/note/user/posted?tab=0&page=0` | 406 | 3/3 为 200 | 每轮返回 10 条笔记摘要 |
| `POST /web_api/sns/v1/search/topic` | 406 | 3/3 为 200 | 每轮返回 10 个话题结果 |

最新复跑命令：

```bash
npm run probe:signed -- --config-dir .xhs --rounds 3 --upload
```

最新复跑摘要：

| 步骤 | 状态 |
| --- | --- |
| `_webmsxyw` 可用 | 是 |
| `commonPatch` 包含发布接口 | 是 |
| 图片上传授权 | 3/3 成功 |
| 笔记列表 | 3/3 成功 |
| 话题搜索 | 3/3 成功 |
| ROS PUT 图片上传 | 200 |

## 图片上传链路

已验证的图片上传流程：

1. 先对上传授权接口生成 `X-s/X-t`。
2. 直连：

```text
GET https://creator.xiaohongshu.com/api/media/v1/upload/creator/permit
query:
  biz_name=spectrum
  scene=image
  file_count=1
  version=1
  source=web
```

3. 返回 `uploadTempPermits[]`，本轮通常包含两个候选授权。
4. 优先选择 `storageType=5` 且包含 `uploadAddr`、`fileIds[0]`、`token` 的授权。
5. 上传图片：

```text
PUT https://<uploadAddr>/<fileIds[0]>
headers:
  authorization: <upload token>
  x-cos-security-token: <upload token>
  content-type: image/png
```

6. ROS PUT 返回 200，body 为空。

发布 payload 后续应引用 `fileIds[0]`，形如：

```text
spectrum/<file-id>
```

## 草稿保存与恢复验证

本轮继续验证了页面级草稿流程。注意：当前观察到的 `暂存离开` 草稿不是远端发布 API，而是保存到当前浏览器本地草稿箱。

入口：

```text
发布页 -> 上传图文 -> 填写标题/正文/图片 -> 暂存离开
```

验证结果：

| 步骤 | 结果 |
| --- | --- |
| 上传测试图片 | 成功 |
| 填写标题和正文 | 成功 |
| 点击 `暂存离开` | 页面提示 `保存成功` |
| 草稿箱入口 | 发布页右上角 `草稿箱(n)` |
| 草稿分类 | 需要切到 `图文笔记(n)` |
| 草稿列表 | 可看到新保存的图文草稿 |
| 点击 `编辑` | 可恢复标题、正文、图片和预览 |
| 恢复后发布按钮 | 可见 |

验证草稿：

```text
标题：草稿点击诊断 1777131964314
正文：草稿点击诊断内容。
保存时间：2026-04-25 23:46:28
```

恢复编辑页后确认：

- 标题输入框恢复为目标标题。
- 正文编辑器恢复为目标正文。
- 页面预览包含目标标题和正文。
- 图片/画布预览存在。
- `暂存离开` 和 `发布` 按钮都可见。

结论：

- 页面级草稿保存和恢复流程已经跑通。
- 草稿箱是本地浏览器草稿，不等同于服务端草稿 API。
- 公开发布仍需要点击恢复后的 `发布` 按钮，并捕获 `POST /web_api/sns/v2/note` 成功响应。

## 公开发布验证

在用户明确确认后，已从本地图文草稿恢复并点击发布。

发布草稿：

```text
标题：草稿点击诊断 1777131964314
正文：草稿点击诊断内容。
```

发布前校验：

| 项 | 结果 |
| --- | --- |
| 图文草稿列表包含目标标题 | 是 |
| 点击 `编辑` 恢复草稿 | 成功 |
| 标题输入框 | `草稿点击诊断 1777131964314` |
| 正文编辑器 | `草稿点击诊断内容。` |
| 图片/媒体预览 | 存在 |
| `发布` 按钮 | 可见 |

最终发布接口：

```text
POST https://edith.xiaohongshu.com/web_api/sns/v2/note
```

响应摘要：

```json
{
  "result": 0,
  "success": true,
  "msg": "",
  "data": {
    "id": "69ece3eb0000000023007f22",
    "score": 10
  },
  "share_link": "https://www.xiaohongshu.com/discovery/item/69ece3eb0000000023007f22",
  "business_bind_results": []
}
```

发布后验证：

| 项 | 结果 |
| --- | --- |
| 发布接口 HTTP 状态 | 200 |
| `success` | true |
| `note_id` | `69ece3eb0000000023007f22` |
| `share_link` | `https://www.xiaohongshu.com/discovery/item/69ece3eb0000000023007f22` |
| 笔记管理页包含目标标题 | 是 |

结论：

- 页面级“草稿恢复 -> 点击发布 -> 发布接口成功 -> 管理页可见”已经跑通。
- 最终发布接口本身已确认可成功返回 `note_id` 和 `share_link`。
- 独立 API client 的下一步是从成功发布抓包中抽取完整 `common` / `image_info` / `video_info` payload schema，并用签名直连复刻同一请求。

## 实现建议

短期探索层可以继续使用 Playwright 作为签名宿主，因为它能稳定加载当前页面运行时并调用：

```js
window._webmsxyw(pathWithQuery, body)
```

正式 CLI 不建议把 Playwright 放入命令运行路径。建议抽象一个签名模块：

```text
sign(pathWithQuery, body?) -> { "X-s": "...", "X-t": "..." }
```

API client 只依赖这个接口，不关心签名脚本如何加载。

推荐分层：

| 层 | 职责 |
| --- | --- |
| `session` | 读取 storage state/cookie/localStorage 派生配置 |
| `signature` | 加载或复用签名运行时，提供 `sign(path, body)` |
| `http client` | 拼 cookie、referer、origin、`X-s/X-t` 并发请求 |
| `media` | 上传授权和 ROS PUT |
| `topic` | 搜索/补全话题 |
| `publish` | 构造 payload、预览、草稿/发布确认 |

下一阶段可先把当前 `probe:signed` 的签名逻辑收敛成内部 helper，再让 `probe:api` 支持 `--signed` 或拆成稳定的 API client 模块。

## 尚未完成

已验证：

- 登录态可复用。
- `_webmsxyw` 可生成 `X-s/X-t`。
- 签名后的 Node 直连 API 可稳定返回 200。
- 图片上传授权和 ROS PUT 可直连跑通。
- 页面级图文草稿保存和恢复可跑通。
- 页面级公开发布成功，最终发布接口返回 `note_id` 和 `share_link`。

未验证：

- 有效 `POST /web_api/sns/v2/note` 的完整 `image_info` schema。
- 保存草稿和正式发布是否完全同一个接口。
- 定时发布、评论权限、复制权限、可见性等字段。
- 真实发布后的 note id、share link 和清理流程。

下一步建议：

1. 提高发布抓包脚本对 `/web_api/sns/v2/note` payload 的 schema 输出能力。
2. 用已上传的 `spectrum/<file-id>` 构造最小图文 payload。
3. 先验证草稿或无效/校验失败 payload 的错误边界。
4. 只有在显式确认时，才执行真实发布和清理验证。
