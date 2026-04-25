#!/usr/bin/env node

import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';

const args = parseArgs();
const dataDir = resolveConfigDir(args.configDir);
const sessionDir = path.join(dataDir, 'session');
const exploreDir = path.join(dataDir, 'explore');
const storageStatePath = path.join(sessionDir, 'storage-state.json');

function usage() {
  console.log(`xhs api probe

Usage:
  node scripts/xhs-api-probe.mjs [--config-dir <dir>] [--note-id <id>]

Options:
  --config-dir <dir>  配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli
  --note-id <id>      用于验证 note detail API，默认取笔记列表第一条
  --help              显示帮助
`);
}

function parseArgs() {
  const out = { configDir: '', noteId: '' };
  const argv = process.argv.slice(2);
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--help' || arg === '-h') {
      usage();
      process.exit(0);
    }
    if (arg === '--config-dir') {
      out.configDir = argv[++i] || '';
      continue;
    }
    if (arg === '--note-id') {
      out.noteId = argv[++i] || '';
      continue;
    }
    throw new Error(`未知参数：${arg}`);
  }
  return out;
}

function resolveConfigDir(configDir) {
  const value =
    configDir ||
    process.env.XHS_CONFIG_DIR ||
    path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config'), 'xhs-creator-cli');
  return path.resolve(value);
}

function domainMatches(cookieDomain, hostname) {
  const domain = cookieDomain.startsWith('.') ? cookieDomain.slice(1) : cookieDomain;
  return hostname === domain || hostname.endsWith(`.${domain}`);
}

function cookieHeaderFor(storageState, rawURL) {
  const url = new URL(rawURL);
  const now = Date.now() / 1000;
  const cookies = storageState.cookies
    .filter((cookie) => domainMatches(cookie.domain, url.hostname))
    .filter((cookie) => !cookie.expires || cookie.expires < 0 || cookie.expires > now)
    .filter((cookie) => !cookie.path || url.pathname.startsWith(cookie.path))
    .map((cookie) => `${cookie.name}=${cookie.value}`);
  return cookies.join('; ');
}

function redactText(value) {
  if (!value) return value;
  return String(value)
    .replace(/("token"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("xsec_token"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("phone"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("userAvatar"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("avatar"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("authorization"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/(speedTestToken=)[^"&\s]+/gi, '$1<redacted>');
}

function normalizeURL(rawURL) {
  const url = new URL(rawURL);
  for (const key of [...url.searchParams.keys()]) {
    if (/token|authorization|cookie|xsec/i.test(key)) {
      url.searchParams.set(key, '<redacted>');
    }
  }
  return url.toString();
}

function summarizeBody(body) {
  if (!body || typeof body !== 'object') return {};
  const data = body.data || {};
  const out = {
    code: body.code ?? body.result,
    success: body.success,
    msg: body.msg,
  };
  if (data.userName || data.name || data.redId || data.red_num) {
    out.user = {
      userName: data.userName || data.name || '',
      role: data.role || '',
      permissionCount: Array.isArray(data.permissions) ? data.permissions.length : undefined,
      redIdPresent: Boolean(data.redId || data.red_num),
      fansCount: data.fans_count,
      followCount: data.follow_count,
      favedCount: data.faved_count,
    };
  }
  if (Array.isArray(data.notes)) {
    out.notes = {
      count: data.notes.length,
      first: data.notes[0]
        ? {
            id: data.notes[0].id,
            title: data.notes[0].display_title || data.notes[0].title || '',
            type: data.notes[0].type,
            time: data.notes[0].time,
            viewCount: data.notes[0].view_count,
          }
        : null,
    };
  }
  if (data.uploadTempPermits) {
    out.upload = {
      permitCount: data.uploadTempPermits.length,
      fileIdsPresent: data.uploadTempPermits.map((permit) => Array.isArray(permit.fileIds) && permit.fileIds.length > 0),
      uploadHosts: data.uploadTempPermits.map((permit) => permit.uploadAddr),
    };
  }
  if (data.topic_info_dtos || data.topic_dto_list || data.topics) {
    const topics = data.topic_info_dtos || data.topic_dto_list || data.topics || [];
    out.topics = {
      count: topics.length,
      first: topics[0] ? { id: topics[0].id, name: topics[0].name } : null,
    };
  }
  if (data.id || data.title || data.desc || data.cover) {
    out.note = {
      id: data.id,
      title: data.title || data.display_title || '',
      hasDesc: Boolean(data.desc),
      hasCover: Boolean(data.cover),
    };
  }
  return out;
}

async function requestJSON(storageState, spec) {
  const cookie = cookieHeaderFor(storageState, spec.url);
  const headers = {
    accept: 'application/json, text/plain, */*',
    'accept-language': 'zh-CN,zh;q=0.9',
    'user-agent':
      'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36',
    referer: spec.referer || 'https://creator.xiaohongshu.com/',
    origin: spec.origin || new URL(spec.url).origin,
  };
  if (cookie) headers.cookie = cookie;
  let body = undefined;
  if (spec.body !== undefined) {
    headers['content-type'] = 'application/json;charset=UTF-8';
    body = JSON.stringify(spec.body);
  }

  const startedAt = Date.now();
  const response = await fetch(spec.url, {
    method: spec.method || (body ? 'POST' : 'GET'),
    headers,
    body,
    redirect: 'manual',
  });
  const text = await response.text();
  let parsed = null;
  try {
    parsed = JSON.parse(text);
  } catch {
    parsed = text.slice(0, 1000);
  }
  return {
    name: spec.name,
    url: normalizeURL(spec.url),
    method: spec.method || (body ? 'POST' : 'GET'),
    status: response.status,
    durationMs: Date.now() - startedAt,
    ok: response.status >= 200 && response.status < 300 && Boolean(parsed?.success || parsed?.code === 0 || parsed?.result === 0),
    summary: summarizeBody(parsed),
    bodySample: redactText(typeof parsed === 'string' ? parsed : JSON.stringify(parsed)).slice(0, 2500),
  };
}

async function main() {
  await fs.mkdir(exploreDir, { recursive: true, mode: 0o700 });
  const storageState = JSON.parse(await fs.readFile(storageStatePath, 'utf8'));
  const specs = [
    {
      name: 'account:user-info',
      url: 'https://creator.xiaohongshu.com/api/galaxy/user/info',
      referer: 'https://creator.xiaohongshu.com/new/home',
    },
    {
      name: 'account:personal-info',
      url: 'https://creator.xiaohongshu.com/api/galaxy/creator/home/personal_info',
      referer: 'https://creator.xiaohongshu.com/new/home',
    },
    {
      name: 'note:list-posted',
      url: 'https://creator.xiaohongshu.com/api/galaxy/v2/creator/note/user/posted?tab=0&page=0',
      referer: 'https://creator.xiaohongshu.com/new/note-manager',
    },
    {
      name: 'upload:image-permit',
      url: 'https://creator.xiaohongshu.com/api/media/v1/upload/creator/permit?biz_name=spectrum&scene=image&file_count=1&version=1&source=web',
      referer: 'https://creator.xiaohongshu.com/publish/publish?source=official',
    },
    {
      name: 'topic:search-direct',
      url: 'https://edith.xiaohongshu.com/web_api/sns/v1/search/topic',
      method: 'POST',
      referer: 'https://creator.xiaohongshu.com/publish/publish?source=official',
      origin: 'https://creator.xiaohongshu.com',
      body: {
        keyword: 'AI工具',
        suggest_topic_request: { title: 'CLI验证测试', desc: 'API 直连验证' },
        page: { page_size: 5, page: 1 },
      },
    },
    {
      name: 'publish:invalid-direct',
      url: 'https://edith.xiaohongshu.com/web_api/sns/v2/note',
      method: 'POST',
      referer: 'https://creator.xiaohongshu.com/publish/publish?source=official',
      origin: 'https://creator.xiaohongshu.com',
      body: { common: { type: 'normal', title: 'invalid-probe' }, image_info: { images: [] }, video_info: null },
    },
  ];

  const results = [];
  for (const spec of specs) {
    try {
      const result = await requestJSON(storageState, spec);
      results.push(result);
      if (spec.name === 'note:list-posted' && !args.noteId) {
        const parsed = JSON.parse(result.bodySample);
        const firstId = parsed?.data?.notes?.[0]?.id;
        if (firstId) args.noteId = firstId;
      }
    } catch (error) {
      results.push({ name: spec.name, url: spec.url, error: String(error?.message || error), ok: false });
    }
  }

  if (args.noteId) {
    const detailSpec = {
      name: 'note:detail-direct',
      url: `https://edith.xiaohongshu.com/web_api/sns/capa/postgw/note/detail?note_id=${encodeURIComponent(args.noteId)}&source=web&edit_mode=1`,
      referer: `https://creator.xiaohongshu.com/publish/update?id=${encodeURIComponent(args.noteId)}&noteType=normal`,
      origin: 'https://creator.xiaohongshu.com',
    };
    try {
      results.push(await requestJSON(storageState, detailSpec));
    } catch (error) {
      results.push({ name: detailSpec.name, url: detailSpec.url, error: String(error?.message || error), ok: false });
    }
  }

  const output = {
    generatedAt: new Date().toISOString(),
    configDir: dataDir,
    storageStatePath,
    results,
  };
  const outPath = path.join(exploreDir, `xhs-api-probe-${new Date().toISOString().replace(/[:.]/g, '-')}.json`);
  await fs.writeFile(outPath, `${JSON.stringify(output, null, 2)}\n`, { mode: 0o600 });
  console.log(
    JSON.stringify(
      {
        outputPath: outPath,
        results: results.map((result) => ({
          name: result.name,
          status: result.status,
          ok: result.ok,
          code: result.summary?.code,
          msg: result.summary?.msg,
          summary: result.summary,
        })),
      },
      null,
      2,
    ),
  );
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
