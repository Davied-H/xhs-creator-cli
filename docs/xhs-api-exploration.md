# 小红书创作者平台 API 探索记录

本记录来自 Playwright 真实打开 `https://creator.xiaohongshu.com` 后，在已登录状态下通过发布页抓取网络请求确认。仓库文档只保留接口形态，不保存真实 cookie、`authorization`、`x-s`、`x-t`、`x-s-common`、上传 token 或真实账号标识。

参考公开资料显示，创作者平台主要提供 PC 端发布笔记、内容管理、数据看板、粉丝画像和互动管理等能力。公开资料没有承诺稳定开放的创作者发布 API，因此本项目以 API 直连探测为最终落地方向，并用 Playwright 做页面运行时探索和字段复验。

## 本地脚本

登录脚本：

```bash
npm run login
```

行为：

- 默认使用 `~/.config/xhs-creator-cli/chrome-profile` 作为 Playwright 持久化浏览器目录。
- 配置目录解析顺序：`--config-dir` > `XHS_CONFIG_DIR` > `~/.config/xhs-creator-cli`。
- 打开 `https://creator.xiaohongshu.com/login` 或创作者平台首页。
- 通过 `GET /api/galaxy/creator/home/personal_info` 一类账号接口轮询确认登录。
- 登录成功后保存：
  - `~/.config/xhs-creator-cli/session/storage-state.json`
  - `~/.config/xhs-creator-cli/session/user.json`

发布页探索脚本：

```bash
XHS_TEST_IMAGE=/absolute/path/cover.png npm run explore:publish
```

纯 API 探测脚本：

```bash
npm run probe:api
```

行为：

- 不启动 Playwright，不打开浏览器。
- 读取 `<config-dir>/session/storage-state.json` 中的 cookie。
- 使用 Node `fetch` 直接调用创作者平台 API。
- 输出脱敏摘要到 `<config-dir>/explore/xhs-api-probe-<timestamp>.json`。
- 用于判定接口是否能进入最终 CLI 的 API client 层。

常用环境变量：

```bash
XHS_TEST_IMAGE=/absolute/path/cover.png
XHS_TEST_TITLE="测试标题"
XHS_TEST_CONTENT="测试正文"
XHS_EXPLORE_DURATION_MS=240000
XHS_HEADLESS=1
```

行为：

- 复用配置目录中的 `chrome-profile` 登录态。
- 打开 `https://creator.xiaohongshu.com/publish/publish?source=official`。
- Hook 页面内 `fetch` 和 `XMLHttpRequest`。
- 监听 Playwright 的 `request` / `response`。
- 尝试上传测试图片，但不会自动点击最终发布按钮。
- 用户手动点击「保存草稿」或「发布」后，脚本继续抓取并输出到 `<config-dir>/explore/xhs-publish-api-<timestamp>.json`。

最近一次发布探索输出：

```text
~/.config/xhs-creator-cli/explore/xhs-publish-api-2026-04-25T14-56-19-943Z.json
```

## 页面与鉴权模型

发布页运行时确认：

- 主要创作者平台域名：`https://creator.xiaohongshu.com`
- 最终发布接口域名：`https://edith.xiaohongshu.com`
- 风控与签名脚本域名：`https://as.xiaohongshu.com`
- 观测/埋点域名：`https://apm-fe.xiaohongshu.com`、`https://t2.xiaohongshu.com`
- 上传域名：`https://ros-upload.xiaohongshu.com`、`https://ros-upload-d4.xhscdn.com`

发布相关 API 普遍带以下请求头：

```text
authorization: <redacted>
x-s: <redacted>
x-t: <redacted>
x-s-common: <redacted>
x-b3-traceid: <redacted>
x-xray-traceid: <redacted>
```

页面会请求反作弊/签名脚本：

```text
POST https://as.xiaohongshu.com/api/sec/v1/sbtsource
payload: { "callFrom": "creator-platform", "appId": "ugc" }

POST https://as.xiaohongshu.com/api/sec/v1/scripting
payload examples:
  { "callFrom": "creator-platform", "callback": "", "type": "ds", "appId": "ugc" }
  { "callFrom": "creator-platform", "callback": "seccallback" }

POST https://as.xiaohongshu.com/api/sec/v1/shield/webprofile
payload: { "platform": "...", "sdkVersion": "...", "svn": "...", "profileData": "<opaque>" }
```

结论：最终 CLI 不复用 Playwright 页面运行时。Playwright 仅作为登录辅助、抓包和字段复验工具；正式 CLI 需要通过 API client 直连。对依赖 `x-s`、`x-t`、`x-s-common`、`authorization` 的接口，需要单独实现或复用签名/鉴权模块。

`storage-state.json` 的 localStorage 中存在 `sdt_source_storage_key`，包含当前签名配置：

- `signVersion`
- `xhsTokenUrl`
- `signUrl`
- `url`
- `commonPatch[]`
- `reportUrl`

其中 `commonPatch[]` 包含 `/web_api/sns/v2/note`，说明发布接口明确走 common patch 签名逻辑。当前 `signUrl` 脚本在非浏览器 VM 中可加载并暴露 `_webmsxyw` 全局函数，但还需要继续确认调用参数、依赖的本地指纹数据和 `x-s-common` 生成流程。

## 纯 API 直连探测

最近一次 API 探测输出：

```text
.xhs/explore/xhs-api-probe-2026-04-25T15-17-27-485Z.json
```

本次只使用 `storage-state.json` 中的 cookie 和常规 HTTP 请求头，不使用 Playwright，也不注入页面运行时签名。

已直连成功：

- `GET https://creator.xiaohongshu.com/api/galaxy/user/info`
- `GET https://creator.xiaohongshu.com/api/galaxy/creator/home/personal_info`

返回验证：

- HTTP 200
- `success=true`
- 可拿到 `userName`
- 可确认 `role=creator`
- 可确认权限数量
- 可拿到关注数、粉丝数、获赞收藏数等账号摘要

裸 cookie 直连失败：

- `GET https://creator.xiaohongshu.com/api/galaxy/v2/creator/note/user/posted?tab=0&page=0`
- `GET https://creator.xiaohongshu.com/api/media/v1/upload/creator/permit?...scene=image...`
- `POST https://edith.xiaohongshu.com/web_api/sns/v1/search/topic`
- `POST https://edith.xiaohongshu.com/web_api/sns/v2/note`

失败表现：

- HTTP 406
- body: `{ "code": -1, "success": false }`

结论：

- `xhs me` 可以优先实现为纯 API。
- `note list`、`upload permit`、`topic search`、`publish` 不能只靠 cookie，需要补齐签名/鉴权头。
- 下一步优先复验 `authorization` 来源、`x-s`/`x-t`/`x-s-common` 生成参数、签名过期时间，以及签名是否绑定 URL、body、时间戳和本地指纹。

## 已验证接口

### 当前账号

```text
GET https://creator.xiaohongshu.com/api/galaxy/user/info
```

关键返回：

- `data.userId`
- `data.userName`
- `data.userAvatar`
- `data.redId`
- `data.role`
- `data.permissions[]`

CLI 用途：

- `xhs me`
- 登录态校验
- 判断是否具备创作者权限

### 上传授权

```text
GET https://creator.xiaohongshu.com/api/media/v1/upload/creator/permit
query:
  biz_name=spectrum
  scene=image|video|preview_video
  file_count=1
  version=1
  source=web
```

关键返回：

```json
{
  "code": 0,
  "success": true,
  "data": {
    "result": { "success": true },
    "uploadTempPermits": [
      {
        "fileIds": ["spectrum/<file-id>"],
        "uploadAddr": "ros-upload.xiaohongshu.com",
        "token": "<redacted>",
        "expireTime": 0,
        "uploadId": 0,
        "storageType": 1,
        "cloudType": 4
      }
    ]
  }
}
```

CLI 用途：

- `xhs publish image ...`
- `xhs upload ...`

注意：

- `token` 是敏感临时上传凭证，不能写入文档或日志。
- 发布 payload 使用 `fileIds[]` 中的 `spectrum/<file-id>`。

### 图片上传

```text
PUT https://ros-upload.xiaohongshu.com/?speedTestToken=<token-like>
```

观测结果：

- 上传授权返回多个候选 `uploadTempPermits`。
- 页面最终上传到 ROS 上传域名。
- 本轮只记录到 `PUT` 成功状态，未在文档中保留二进制请求体或上传 token。

后续需要复验：

- `PUT` 是否直接使用授权返回的 `token` 作为 URL query 或请求头。
- 图片尺寸、格式、MIME、文件名对后续发布 payload 的影响。
- 多图上传时 `file_count` 与 `image_info` 的字段形态。

### 话题推荐

显式推荐话题：

```text
POST https://creator.xiaohongshu.com/api/galaxy/v2/creator/recommend/overt/topics
payload: {
  "title": "<title>",
  "desc": "<desc>",
  "file_ids": "spectrum/<file-id>",
  "source": 2,
  "topic_round_start_time": 0
}
```

正文联想话题：

```text
POST https://creator.xiaohongshu.com/api/galaxy/v2/creator/recommend/suggest/topics
payload: {
  "title": "<title>",
  "desc": "<desc-with-topic-markers>",
  "file_ids": ["spectrum/<file-id>"],
  "topic_round_start_time": 0
}
```

返回包含：

- `topic_dto_list[].id`
- `topic_dto_list[].name`
- `topic_dto_list[].link`
- `topic_dto_list[].discuss_num`
- `topic_dto_list[].discuss_num_desc`

CLI 用途：

- `xhs topic suggest --title ... --content ... --image ...`
- 发布前自动补全 topic id

### 话题搜索

```text
POST https://edith.xiaohongshu.com/web_api/sns/v1/search/topic
payload: {
  "keyword": "<topic-keyword>",
  "suggest_topic_request": {
    "title": "<title>",
    "desc": "<desc>"
  },
  "page": { "page_size": 20, "page": 1 }
}
```

返回包含：

- `topic_info_dtos[].id`
- `topic_info_dtos[].name`
- `topic_info_dtos[].link`
- `topic_info_dtos[].view_num`
- `topic_info_dtos[].type`

CLI 用途：

- `xhs topic search <keyword>`
- 发布前将 `#话题` 解析为发布 payload 所需 `hash_tag[]`

### 图文发布

```text
POST https://edith.xiaohongshu.com/web_api/sns/v2/note
payload top-level:
  common
  image_info
  video_info
```

本轮验证结果：

```json
{
  "result": 0,
  "success": true,
  "msg": "",
  "data": {
    "id": "<note-id>",
    "score": 10
  },
  "share_link": "https://www.xiaohongshu.com/discovery/item/<note-id>",
  "business_bind_results": []
}
```

`common` 关键字段：

- `type`: `"normal"`
- `note_id`: 新发布为空字符串
- `source`: JSON 字符串，包含 `type=web`、`subType=official`、`systemId=web`
- `title`: 标题
- `desc`: 正文，话题以 `#话题名[话题]#` 形式存在
- `ats`: at 用户数组
- `hash_tag`: 话题对象数组，包含 `id`、`name`、`type`、可选 `link`
- `business_binds`: JSON 字符串，包含定时发布、合集、共创、复制权限、评论权限等绑定配置
- `privacy_info`: 可见性配置
- `goods_info`: 商品信息
- `biz_relations`: 业务关系
- `capa_trace_info`: 推荐标题/推荐话题使用情况等追踪信息

后续需要复验：

- `image_info` 的完整字段结构，本轮输出脚本只保存了 payload 头部样本，后续需要提高特定接口的 body 样本上限或输出 JSON schema。
- 保存草稿和正式发布是否同一个接口、是否通过 `business_binds.notePostTiming` 或其他字段区分。
- 定时发布、可见性、评论权限、合集、共创等开关对应字段。
- 视频发布是否仍使用同一接口，只是 `video_info` 有效。

## 发布链路初步顺序

1. 打开发布页。
2. 页面加载风控脚本和账号信息。
3. 调用上传授权接口，按 `scene=image` 获取 `uploadTempPermits[]`。
4. 将图片二进制 `PUT` 到 ROS 上传地址。
5. 使用上传返回/授权返回的 `spectrum/<file-id>` 请求话题推荐。
6. 用户输入或选择话题后，请求话题搜索/推荐接口补齐 topic id。
7. 点击发布后，`POST /web_api/sns/v2/note`。
8. 成功后页面跳转到 `/publish/success`，响应包含 `note-id` 和 `share_link`。

## 风险与边界

- 请求签名由页面运行时生成，纯 HTTP 复刻成本高且容易触发风控。
- 上传 token、authorization、cookie、签名头和配置目录下的登录态都属于敏感字段，必须脱敏且不能提交。
- 发布是公开写操作，CLI 必须默认 `--draft` 或要求 `--confirm`。
- 批量发布、批量互动、规避验证码不纳入项目目标。
- 探索脚本默认不自动点击最终发布按钮，需要用户手动确认。

## 参考资料

- 小红书创作者平台入口：`https://creator.xiaohongshu.com`
- 公开资料提到创作者平台提供发布、数据看板、粉丝画像、内容管理等能力。
- `xhs` 项目文档说明其封装了小红书网页端和创作服务页请求，可作为后续比对参考。
