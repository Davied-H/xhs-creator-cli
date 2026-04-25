#!/usr/bin/env node

import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import zlib from 'node:zlib';
import { promisify } from 'node:util';
import { chromium } from 'playwright';

const deflate = promisify(zlib.deflate);

const args = parseArgs();
const dataDir = resolveConfigDir(args.configDir);
const profileDir = path.join(dataDir, 'chrome-profile');
const exploreDir = path.join(dataDir, 'explore');
const tmpDir = path.join(dataDir, 'tmp');
const headless = process.env.XHS_HEADLESS !== '0';
const publishURL = `https://creator.xiaohongshu.com/publish/publish?source=official&signed_probe=${Date.now()}`;

function usage() {
  console.log(`xhs signed api probe

Usage:
  node scripts/xhs-signed-api-probe.mjs [--config-dir <dir>] [--rounds <n>] [--upload] [--image <path>]

Options:
  --config-dir <dir>  配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli
  --rounds <n>        稳定性验证轮数，默认 3
  --upload            获取图片上传授权后执行一次 ROS PUT 测试，不发布笔记
  --image <path>      ROS PUT 测试图片，默认自动生成测试 PNG 到配置目录 tmp/
  --help              显示帮助
`);
}

function parseArgs() {
  const out = {
    configDir: '',
    rounds: 3,
    upload: false,
    image: '',
  };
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
    if (arg === '--rounds') {
      out.rounds = Math.max(1, Number(argv[++i] || 3));
      continue;
    }
    if (arg === '--upload') {
      out.upload = true;
      continue;
    }
    if (arg === '--image') {
      out.image = argv[++i] || '';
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

async function ensureDirs() {
  await fs.mkdir(exploreDir, { recursive: true, mode: 0o700 });
  await fs.mkdir(tmpDir, { recursive: true, mode: 0o700 });
}

function domainMatches(cookieDomain, hostname) {
  const domain = cookieDomain.startsWith('.') ? cookieDomain.slice(1) : cookieDomain;
  return hostname === domain || hostname.endsWith(`.${domain}`);
}

function cookieHeaderFor(cookies, rawURL) {
  const url = new URL(rawURL);
  return cookies
    .filter((cookie) => domainMatches(cookie.domain, url.hostname))
    .filter((cookie) => !cookie.path || url.pathname.startsWith(cookie.path))
    .map((cookie) => `${cookie.name}=${cookie.value}`)
    .join('; ');
}

function normalizeURL(rawURL) {
  try {
    const url = new URL(rawURL);
    for (const key of [...url.searchParams.keys()]) {
      if (/token|authorization|cookie|xsec|session|speed/i.test(key)) {
        url.searchParams.set(key, '<redacted>');
      }
    }
    return url.toString();
  } catch {
    return rawURL;
  }
}

function summarizeBody(body) {
  if (!body || typeof body !== 'object') return { type: typeof body };
  const data = body.data || {};
  const topics = data.topic_info_dtos || data.topic_dto_list || data.topics;
  return {
    code: body.code ?? body.result,
    success: body.success,
    msg: body.msg || '',
    keys: Object.keys(body).slice(0, 12),
    uploadPermitCount: Array.isArray(data.uploadTempPermits) ? data.uploadTempPermits.length : undefined,
    uploadHosts: Array.isArray(data.uploadTempPermits)
      ? [...new Set(data.uploadTempPermits.map((permit) => permit.uploadAddr).filter(Boolean))]
      : undefined,
    notesCount: Array.isArray(data.notes) ? data.notes.length : undefined,
    topicCount: Array.isArray(topics) ? topics.length : undefined,
    noteIdPresent: Boolean(data.id),
    shareLinkPresent: Boolean(body.share_link),
  };
}

function summarizePermit(permit) {
  if (!permit) return null;
  const fileId = Array.isArray(permit.fileIds) ? permit.fileIds[0] : '';
  return {
    uploadHost: permit.uploadAddr || '',
    storageType: permit.storageType,
    cloudType: permit.cloudType,
    uploadIdPresent: permit.uploadId !== undefined,
    tokenPresent: Boolean(permit.token),
    fileIdPrefix: fileId ? String(fileId).split('/')[0] : '',
    fileIdLength: fileId ? String(fileId).length : 0,
    expireTimePresent: Boolean(permit.expireTime),
  };
}

function pickPermit(body) {
  const permits = body?.data?.uploadTempPermits || [];
  return (
    permits.find((permit) => permit.storageType === 5 && permit.uploadAddr && permit.fileIds?.[0] && permit.token) ||
    permits.find((permit) => permit.uploadAddr && permit.fileIds?.[0] && permit.token) ||
    null
  );
}

async function createTestImage() {
  if (args.image) return path.resolve(args.image);
  const out = path.join(tmpDir, 'xhs-signed-probe-card.png');
  const width = 900;
  const height = 1200;
  const raw = Buffer.alloc((width * 4 + 1) * height);
  for (let y = 0; y < height; y += 1) {
    const row = y * (width * 4 + 1);
    raw[row] = 0;
    for (let x = 0; x < width; x += 1) {
      const i = row + 1 + x * 4;
      raw[i] = 238 - Math.floor((y / height) * 18);
      raw[i + 1] = 244 - Math.floor((x / width) * 18);
      raw[i + 2] = 246;
      raw[i + 3] = 255;
      if (x > 96 && x < width - 96 && y > 150 && y < 225) {
        raw[i] = 34;
        raw[i + 1] = 45;
        raw[i + 2] = 62;
      }
      if (x > 96 && x < width - 96 && y > 340 && y < height - 150 && (x + y) % 54 < 27) {
        raw[i] = 110;
        raw[i + 1] = 151;
        raw[i + 2] = 132;
      }
    }
  }

  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  const png = Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    chunk('IHDR', ihdr),
    chunk('IDAT', await deflate(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
  await fs.writeFile(out, png, { mode: 0o600 });
  return out;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length, 0);
  const name = Buffer.from(type);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([name, data])), 0);
  return Buffer.concat([len, name, data, crc]);
}

function crc32(buf) {
  let crc = ~0;
  for (const b of buf) {
    crc ^= b;
    for (let k = 0; k < 8; k += 1) {
      crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
    }
  }
  return (~crc) >>> 0;
}

async function launchContext() {
  return chromium.launchPersistentContext(profileDir, {
    channel: process.env.XHS_PLAYWRIGHT_CHANNEL || 'chrome',
    headless,
    viewport: { width: 1440, height: 980 },
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    ignoreHTTPSErrors: true,
    args: ['--no-proxy-server'],
  });
}

async function signedHeaders(page, spec) {
  return page.evaluate(
    ({ signPath, body }) => {
      if (typeof window._webmsxyw !== 'function') {
        throw new Error('window._webmsxyw is not available');
      }
      return window._webmsxyw(signPath, body);
    },
    { signPath: spec.signPath, body: spec.body },
  );
}

async function requestJSON({ spec, headers, body }) {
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
    parsed = text.slice(0, 500);
  }
  return {
    name: spec.name,
    url: normalizeURL(spec.url),
    method: spec.method || (body ? 'POST' : 'GET'),
    status: response.status,
    durationMs: Date.now() - startedAt,
    ok: response.status >= 200 && response.status < 300 && Boolean(parsed?.success || parsed?.code === 0 || parsed?.result === 0),
    summary: summarizeBody(parsed),
    permit: spec.name === 'upload:image-permit' ? summarizePermit(pickPermit(parsed)) : undefined,
    rawPermit: spec.name === 'upload:image-permit' ? pickPermit(parsed) : undefined,
  };
}

async function callSigned(page, cookies, spec) {
  const signed = await signedHeaders(page, spec);
  const headers = {
    accept: 'application/json, text/plain, */*',
    'accept-language': 'zh-CN,zh;q=0.9',
    'user-agent':
      'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36',
    referer: spec.referer || 'https://creator.xiaohongshu.com/',
    origin: spec.origin || new URL(spec.url).origin,
    cookie: cookieHeaderFor(cookies, spec.url),
    ...signed,
  };
  let body = undefined;
  if (spec.body !== undefined) {
    headers['content-type'] = 'application/json;charset=UTF-8';
    body = JSON.stringify(spec.body);
  }
  return requestJSON({ spec, headers, body });
}

async function uploadImage(permit, imagePath) {
  const image = await fs.readFile(imagePath);
  const fileId = permit?.fileIds?.[0];
  const uploadURL = `https://${permit.uploadAddr}/${fileId}`;
  const startedAt = Date.now();
  const response = await fetch(uploadURL, {
    method: 'PUT',
    headers: {
      authorization: permit.token,
      'cache-control': 'no-cache',
      'content-type': 'image/png',
      referer: 'https://creator.xiaohongshu.com/',
      'user-agent':
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36',
      'x-cos-security-token': permit.token,
    },
    body: image,
  });
  const text = await response.text().catch(() => '');
  return {
    attempted: true,
    status: response.status,
    ok: response.ok,
    durationMs: Date.now() - startedAt,
    uploadHost: permit.uploadAddr,
    storageType: permit.storageType,
    fileIdPrefix: String(fileId).split('/')[0],
    fileIdLength: String(fileId).length,
    bodyLength: text.length,
  };
}

async function main() {
  await ensureDirs();
  const context = await launchContext();
  const page = context.pages()[0] || (await context.newPage());
  page.setDefaultTimeout(45000);

  const specs = [
    {
      name: 'upload:image-permit',
      url: 'https://creator.xiaohongshu.com/api/media/v1/upload/creator/permit?biz_name=spectrum&scene=image&file_count=1&version=1&source=web',
      signPath: '/api/media/v1/upload/creator/permit?biz_name=spectrum&scene=image&file_count=1&version=1&source=web',
      referer: 'https://creator.xiaohongshu.com/publish/publish?source=official',
    },
    {
      name: 'note:list-posted',
      url: 'https://creator.xiaohongshu.com/api/galaxy/v2/creator/note/user/posted?tab=0&page=0',
      signPath: '/api/galaxy/v2/creator/note/user/posted?tab=0&page=0',
      referer: 'https://creator.xiaohongshu.com/new/note-manager',
    },
    {
      name: 'topic:search',
      url: 'https://edith.xiaohongshu.com/web_api/sns/v1/search/topic',
      signPath: '/web_api/sns/v1/search/topic',
      method: 'POST',
      referer: 'https://creator.xiaohongshu.com/publish/publish?source=official',
      origin: 'https://creator.xiaohongshu.com',
      body: {
        keyword: 'AI工具',
        suggest_topic_request: { title: '签名 API 稳定性验证', desc: 'xhs-creator-cli API 探测' },
        page: { page_size: 5, page: 1 },
      },
    },
  ];

  const output = {
    generatedAt: new Date().toISOString(),
    configDir: dataDir,
    options: {
      rounds: args.rounds,
      upload: args.upload,
    },
    publishURL,
    signer: null,
    results: [],
    upload: null,
  };

  try {
    await page.goto(publishURL, { waitUntil: 'domcontentloaded', timeout: 60000 });
    await page.waitForFunction(() => typeof window._webmsxyw === 'function', null, { timeout: 30000 });
    await page.waitForTimeout(2500);

    output.signer = await page.evaluate(() => {
      const sdtRaw = localStorage.getItem('sdt_source_storage_key');
      let sdt = null;
      try {
        sdt = JSON.parse(sdtRaw);
      } catch {
        sdt = null;
      }
      return {
        webmsxywAvailable: typeof window._webmsxyw === 'function',
        webmsxywArity: typeof window._webmsxyw === 'function' ? window._webmsxyw.length : null,
        signVersion: sdt?.signVersion,
        desVersion: sdt?.desVersion,
        commonPatchCount: Array.isArray(sdt?.commonPatch) ? sdt.commonPatch.length : null,
        commonPatchIncludesNote: Array.isArray(sdt?.commonPatch)
          ? sdt.commonPatch.some((item) => String(item).includes('/web_api/sns/v2/note'))
          : false,
        signUrlHostPath: (() => {
          try {
            const url = new URL(sdt?.signUrl || '');
            return `${url.hostname}${url.pathname}`;
          } catch {
            return '';
          }
        })(),
        tokenUrlHostPath: (() => {
          try {
            const url = new URL(sdt?.xhsTokenUrl || '');
            return `${url.hostname}${url.pathname}`;
          } catch {
            return '';
          }
        })(),
      };
    });

    const cookies = await context.cookies();
    let latestPermit = null;
    for (let round = 1; round <= args.rounds; round += 1) {
      for (const spec of specs) {
        const result = await callSigned(page, cookies, spec);
        output.results.push({
          round,
          name: result.name,
          method: result.method,
          url: result.url,
          status: result.status,
          durationMs: result.durationMs,
          ok: result.ok,
          summary: result.summary,
          permit: result.permit,
        });
        if (spec.name === 'upload:image-permit' && result.rawPermit) {
          latestPermit = result.rawPermit;
        }
        await page.waitForTimeout(600);
      }
    }

    if (args.upload) {
      if (!latestPermit) {
        output.upload = { attempted: false, reason: '未获取到可用上传授权' };
      } else {
        const imagePath = await createTestImage();
        output.upload = {
          imagePath,
          permit: summarizePermit(latestPermit),
          ...(await uploadImage(latestPermit, imagePath)),
        };
      }
    }
  } finally {
    const outPath = path.join(exploreDir, `xhs-signed-api-probe-${new Date().toISOString().replace(/[:.]/g, '-')}.json`);
    await fs.writeFile(outPath, `${JSON.stringify(output, null, 2)}\n`, { mode: 0o600 });
    output.outputPath = outPath;
    console.log(
      JSON.stringify(
        {
          outputPath: outPath,
          signer: output.signer,
          results: output.results.map((result) => ({
            round: result.round,
            name: result.name,
            status: result.status,
            ok: result.ok,
            code: result.summary?.code,
            success: result.summary?.success,
            msg: result.summary?.msg,
            durationMs: result.durationMs,
            uploadPermitCount: result.summary?.uploadPermitCount,
            notesCount: result.summary?.notesCount,
            topicCount: result.summary?.topicCount,
          })),
          upload: output.upload
            ? {
                attempted: output.upload.attempted,
                status: output.upload.status,
                ok: output.upload.ok,
                uploadHost: output.upload.uploadHost,
                storageType: output.upload.storageType,
                fileIdPrefix: output.upload.fileIdPrefix,
                fileIdLength: output.upload.fileIdLength,
              }
            : null,
        },
        null,
        2,
      ),
    );
    await context.close();
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
