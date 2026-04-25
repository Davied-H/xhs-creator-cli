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
const title =
  args.title || `CLI验证测试 ${new Date().toISOString().slice(0, 16).replace('T', ' ')}`;
const content =
  args.content ||
  '这是一条 xhs-creator-cli 自动化验证测试内容，用于验证图文上传、表单填写和发布入口。验证结束后会清理。';

function usage() {
  console.log(`xhs validate common

Usage:
  node scripts/xhs-validate-common.mjs [--config-dir <dir>] [--image <path>] [--publish] [--cleanup]

Options:
  --config-dir <dir>  配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli
  --image <path>      图文验证图片，默认自动生成一张测试 PNG 到配置目录 tmp/
  --title <text>      测试标题
  --content <text>    测试正文
  --publish           点击发布按钮，产生真实笔记
  --cleanup           --publish 成功后尝试删除该测试笔记
  --help              显示帮助
`);
}

function parseArgs() {
  const out = {
    configDir: '',
    image: '',
    title: '',
    content: '',
    publish: false,
    cleanup: false,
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
    if (arg === '--image') {
      out.image = argv[++i] || '';
      continue;
    }
    if (arg === '--title') {
      out.title = argv[++i] || '';
      continue;
    }
    if (arg === '--content') {
      out.content = argv[++i] || '';
      continue;
    }
    if (arg === '--publish') {
      out.publish = true;
      continue;
    }
    if (arg === '--cleanup') {
      out.cleanup = true;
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

function normalizeURL(rawURL) {
  try {
    const url = new URL(rawURL);
    if (url.searchParams.has('speedTestToken')) {
      url.searchParams.set('speedTestToken', '<redacted>');
    }
    for (const key of [...url.searchParams.keys()]) {
      if (/token|authorization|cookie|xsec/i.test(key)) {
        url.searchParams.set(key, '<redacted>');
      }
    }
    return url.toString();
  } catch {
    return rawURL;
  }
}

function redactText(value) {
  if (!value) return value;
  return String(value)
    .replace(/("token"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("xsec_token"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("phone"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/("authorization"\s*:\s*")[^"]+/gi, '$1<redacted>')
    .replace(/(speedTestToken=)[^"&\s]+/gi, '$1<redacted>')
    .replace(/(web_session|a1|webId|gid|access-token|access_token|csrf|xsec_token|xsec_source)[=:]"?[^"&\s,}]+/gi, '$1=<redacted>');
}

function summarizeUser(body) {
  const data = body?.data || {};
  return {
    success: Boolean(body?.success || body?.code === 0 || body?.result === 0),
    userName: data.userName || data.name || '',
    redIdPresent: Boolean(data.redId || data.red_num),
    role: data.role || '',
    permissionCount: Array.isArray(data.permissions) ? data.permissions.length : undefined,
    fansCount: data.fans_count,
    followCount: data.follow_count,
    favedCount: data.faved_count,
  };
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

function shouldRecord(rawURL) {
  try {
    const url = new URL(rawURL);
    return (
      url.hostname.includes('xiaohongshu.com') ||
      url.hostname.includes('xhscdn.com') ||
      url.hostname.includes('ros-upload')
    );
  } catch {
    return false;
  }
}

function interestingURL(rawURL) {
  return /user\/info|personal_info|note|publish|upload|permit|topic|collection|posted|search|permission|business_bind|ros-upload/i.test(
    rawURL,
  );
}

function attachRecorder(page, records) {
  page.on('response', async (response) => {
    const url = response.url();
    if (!shouldRecord(url) || !interestingURL(url)) return;
    const request = response.request();
    const item = {
      at: new Date().toISOString(),
      method: request.method(),
      status: response.status(),
      url: normalizeURL(url),
    };
    const ctype = response.headers()['content-type'] || '';
    if (ctype.includes('application/json') || url.includes('/api/')) {
      try {
        item.bodySample = redactText(await response.text()).slice(0, 2500);
      } catch (error) {
        item.bodyError = String(error?.message || error);
      }
    }
    records.push(item);
  });
}

async function fetchJSON(page, endpoint, options = {}) {
  return page.evaluate(
    async ({ endpoint: innerEndpoint, options: innerOptions }) => {
      const url = new URL(innerEndpoint, location.origin).toString();
      const res = await fetch(url, {
        credentials: 'include',
        headers: { accept: 'application/json, text/plain, */*' },
        ...innerOptions,
      });
      const text = await res.text();
      let body = null;
      try {
        body = JSON.parse(text);
      } catch {
        body = text.slice(0, 500);
      }
      return { endpoint: innerEndpoint, status: res.status, body };
    },
    { endpoint, options },
  );
}

async function validateAccount(page) {
  await page.goto('https://creator.xiaohongshu.com/new/home', {
    waitUntil: 'domcontentloaded',
    timeout: 60000,
  });
  await page.waitForTimeout(5000);
  const probes = [];
  for (const endpoint of [
    '/api/galaxy/user/info',
    '/api/galaxy/creator/home/personal_info',
    '/api/galaxy/v2/creator/datacenter/account/base',
  ]) {
    try {
      probes.push(await fetchJSON(page, endpoint));
    } catch (error) {
      probes.push({ endpoint, error: String(error?.message || error) });
    }
  }
  return {
    probes: probes.map((probe) => ({
      endpoint: probe.endpoint,
      status: probe.status,
      summary: summarizeUser(probe.body),
      ok: probe.status === 200 && Boolean(probe.body?.success || probe.body?.code === 0 || probe.body?.result === 0),
    })),
  };
}

async function createTestImage() {
  if (args.image) return path.resolve(args.image);
  const out = path.join(tmpDir, 'xhs-validation-card.png');
  const width = 900;
  const height = 1200;
  const raw = Buffer.alloc((width * 4 + 1) * height);
  for (let y = 0; y < height; y += 1) {
    const row = y * (width * 4 + 1);
    raw[row] = 0;
    for (let x = 0; x < width; x += 1) {
      const i = row + 1 + x * 4;
      raw[i] = 244 - Math.floor((y / height) * 28);
      raw[i + 1] = 248 - Math.floor((x / width) * 24);
      raw[i + 2] = 250 - Math.floor((y / height) * 18);
      raw[i + 3] = 255;
      if ((x > 86 && x < width - 86 && y > 120 && y < 220) || (x > 86 && x < width - 86 && y > 275 && y < 330)) {
        raw[i] = 44;
        raw[i + 1] = 55;
        raw[i + 2] = 70;
      }
      if (x > 86 && x < width - 86 && y > 390 && y < height - 120 && (x + y) % 46 < 23) {
        raw[i] = 112;
        raw[i + 1] = 155;
        raw[i + 2] = 128;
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

async function switchToImageTab(page) {
  await page.evaluate(() => {
    const tabs = [...document.querySelectorAll('.creator-tab')];
    const visible = tabs.find((tab) => {
      const text = (tab.innerText || tab.textContent || '').trim();
      const rect = tab.getBoundingClientRect();
      return text === '上传图文' && rect.x >= 0 && rect.y >= 0 && rect.width > 0 && rect.height > 0;
    });
    visible?.click();
  });
  await page.waitForTimeout(2500);
  if (!(await page.locator('text=上传图片，或写文字生成图片').count())) {
    await page.mouse.click(433, 101);
    await page.waitForTimeout(3500);
  }
}

async function validatePublishForm(page, imagePath) {
  await page.goto('https://creator.xiaohongshu.com/publish/publish?source=official', {
    waitUntil: 'domcontentloaded',
    timeout: 60000,
  });
  await page.waitForTimeout(5000);
  await switchToImageTab(page);
  const imageTabReady = await page.locator('text=上传图片，或写文字生成图片').count();

  await page.locator('input[type=file]').first().setInputFiles(imagePath);
  await page.waitForTimeout(18000);

  const titleInput = page.locator('input[placeholder*="标题"]').first();
  await titleInput.fill(title);
  const editor = page.locator('[contenteditable="true"]').first();
  await editor.click();
  await editor.fill(content).catch(async () => {
    await page.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A');
    await page.keyboard.type(content);
  });
  await page.waitForTimeout(3000);

  const state = await page.evaluate(() => {
    const titleEl = document.querySelector('input[placeholder*="标题"]');
    const editorEl = document.querySelector('[contenteditable="true"]');
    const publishButtons = [...document.querySelectorAll('button')].filter(
      (button) => (button.innerText || button.textContent || '').trim() === '发布',
    );
    return {
      href: location.href,
      bodyText: document.body.innerText.slice(0, 3000),
      titleValue: titleEl?.value || '',
      editorText: (editorEl?.innerText || editorEl?.textContent || '').trim(),
      publishButtonCount: publishButtons.length,
      publishButtonDisabled: publishButtons.map((button) => Boolean(button.disabled || button.getAttribute('aria-disabled'))),
    };
  });

  return {
    imagePath,
    imageTabReady: imageTabReady > 0,
    titleFilled: state.titleValue === title,
    contentFilled: state.editorText.includes(content.slice(0, 20)),
    publishButtonVisible: state.publishButtonCount > 0,
    state,
  };
}

async function clickPublish(page) {
  const publishButton = page
    .locator('button')
    .filter({ hasText: /^发布$/ })
    .last();
  const responsePromise = page
    .waitForResponse(
      (response) =>
        response.url().includes('/web_api/sns/v2/note') &&
        response.request().method() === 'POST',
      { timeout: 90000 },
    )
    .catch(() => null);

  await publishButton.click();
  let response = await responsePromise;
  if (!response) {
    const confirm = page
      .locator('button')
      .filter({ hasText: /^(确定|确认|确认发布|发布)$/ })
      .last();
    if (await confirm.count()) {
      await confirm.click().catch(() => {});
      response = await page
        .waitForResponse(
          (item) =>
            item.url().includes('/web_api/sns/v2/note') &&
            item.request().method() === 'POST',
          { timeout: 90000 },
        )
        .catch(() => null);
    }
  }
  if (!response) {
    return {
      attempted: true,
      success: false,
      error: '未捕获到发布接口响应，可能被二次确认或风控拦截',
      pageText: await page.evaluate(() => document.body.innerText.slice(0, 3000)).catch(() => ''),
    };
  }

  const raw = await response.text();
  let body = null;
  try {
    body = JSON.parse(raw);
  } catch {
    body = raw;
  }
  return {
    attempted: true,
    status: response.status(),
    success: response.status() === 200 && Boolean(body?.success),
    noteId: body?.data?.id || '',
    shareLink: body?.share_link || '',
    body: JSON.parse(redactText(JSON.stringify(body))),
  };
}

async function validateManager(page, searchKeyword = 'Agent') {
  await page.goto('https://creator.xiaohongshu.com/new/note-manager', {
    waitUntil: 'domcontentloaded',
    timeout: 60000,
  });
  await page.waitForTimeout(8000);

  const list = await page.evaluate(() => {
    const text = document.body.innerText;
    const titles = [...text.matchAll(/\n([^\n]+)\n发布于\s+(\d{4}年[^\n]+)/g)]
      .map((match) => ({ title: match[1], publishedAt: match[2] }))
      .slice(0, 10);
    const totalMatch = text.match(/全部笔记\((\d+)\)/);
    return {
      href: location.href,
      total: totalMatch ? Number(totalMatch[1]) : null,
      titles,
      hasPermissionSetting: text.includes('权限设置'),
      hasPin: text.includes('置顶'),
      hasEdit: text.includes('编辑'),
      hasDelete: text.includes('删除'),
    };
  });

  let search = null;
  const searchInput = page.locator('input[placeholder*=搜索]').first();
  if (await searchInput.count()) {
    await searchInput.fill(searchKeyword);
    await searchInput.press('Enter').catch(() => {});
    await page.waitForTimeout(5000);
    search = await page.evaluate((keyword) => ({
      keyword,
      href: location.href,
      textSample: document.body.innerText.slice(0, 1200),
      found: !document.body.innerText.includes('没有找到相关笔记'),
    }), searchKeyword);
  }

  await page.goto('https://creator.xiaohongshu.com/new/note-manager', {
    waitUntil: 'domcontentloaded',
    timeout: 60000,
  });
  await page.waitForTimeout(6000);
  let edit = { attempted: false };
  const firstEdit = page.getByText('编辑', { exact: true }).first();
  if (await firstEdit.count()) {
    await firstEdit.click();
    await page.waitForTimeout(10000);
    edit = await page.evaluate(() => ({
      attempted: true,
      href: location.href,
      loadedUpdatePage: location.href.includes('/publish/update'),
      textSample: document.body.innerText.slice(0, 1200),
      titleValue: document.querySelector('input[placeholder*="标题"]')?.value || '',
    }));
  }

  return { list, search, edit };
}

async function cleanupNote(page, noteTitle, noteId) {
  if (!noteId) return { attempted: false, reason: '没有 noteId' };
  await page.goto('https://creator.xiaohongshu.com/new/note-manager', {
    waitUntil: 'domcontentloaded',
    timeout: 60000,
  });
  await page.waitForTimeout(8000);
  const searchInput = page.locator('input[placeholder*=搜索]').first();
  if (await searchInput.count()) {
    await searchInput.fill(noteTitle);
    await searchInput.press('Enter').catch(() => {});
    await page.waitForTimeout(6000);
  }

  const hasTitle = await page.getByText(noteTitle, { exact: true }).count();
  if (!hasTitle) {
    return {
      attempted: true,
      success: false,
      reason: '管理页未搜索到刚发布的测试笔记，未执行删除',
      noteId,
    };
  }

  const responsePromise = page
    .waitForResponse(
      (response) =>
        /delete|remove|permission|note/i.test(response.url()) &&
        response.request().method() !== 'GET',
      { timeout: 60000 },
    )
    .catch(() => null);

  await page.getByText('删除', { exact: true }).first().click();
  await page.waitForTimeout(1500);
  const confirm = page
    .locator('button')
    .filter({ hasText: /^(确定|确认|删除|确认删除)$/ })
    .last();
  if (await confirm.count()) {
    await confirm.click().catch(() => {});
  }
  const response = await responsePromise;
  const pageText = await page.evaluate(() => document.body.innerText.slice(0, 1500)).catch(() => '');
  if (!response) {
    return {
      attempted: true,
      success: false,
      reason: '未捕获到删除接口响应',
      noteId,
      pageText,
    };
  }
  let body = null;
  try {
    body = JSON.parse(await response.text());
  } catch {
    body = null;
  }
  return {
    attempted: true,
    success: response.status() === 200 && Boolean(body?.success || body?.code === 0 || body?.result === 0),
    status: response.status(),
    url: normalizeURL(response.url()),
    body: body ? JSON.parse(redactText(JSON.stringify(body))) : null,
    pageText,
    noteId,
  };
}

async function main() {
  await ensureDirs();
  const imagePath = await createTestImage();
  const context = await launchContext();
  const page = context.pages()[0] || (await context.newPage());
  page.setDefaultTimeout(30000);
  const network = [];
  attachRecorder(page, network);

  const output = {
    generatedAt: new Date().toISOString(),
    configDir: dataDir,
    options: {
      publish: args.publish,
      cleanup: args.cleanup,
      imagePath,
      title,
    },
  };

  try {
    output.account = await validateAccount(page);
    output.publishForm = await validatePublishForm(page, imagePath);
    if (args.publish) {
      output.publish = await clickPublish(page);
      if (args.cleanup) {
        output.cleanup = await cleanupNote(page, title, output.publish.noteId);
      }
    } else {
      output.publish = { attempted: false, reason: '未传 --publish，未点击真实发布按钮' };
    }
    output.manager = await validateManager(page, args.publish ? title : 'Agent');
  } finally {
    output.network = network;
    const outPath = path.join(exploreDir, `xhs-common-validation-${new Date().toISOString().replace(/[:.]/g, '-')}.json`);
    await fs.writeFile(outPath, `${JSON.stringify(output, null, 2)}\n`, { mode: 0o600 });
    output.outputPath = outPath;
    console.log(
      JSON.stringify(
        {
          outputPath: outPath,
          accountOK: output.account?.probes?.some((probe) => probe.ok),
          publishForm: output.publishForm
            ? {
                imageTabReady: output.publishForm.imageTabReady,
                titleFilled: output.publishForm.titleFilled,
                contentFilled: output.publishForm.contentFilled,
                publishButtonVisible: output.publishForm.publishButtonVisible,
              }
            : null,
          publish: output.publish
            ? {
                attempted: output.publish.attempted,
                success: output.publish.success,
                noteId: output.publish.noteId,
                shareLink: output.publish.shareLink,
                reason: output.publish.reason,
                error: output.publish.error,
              }
            : null,
          cleanup: output.cleanup
            ? {
                attempted: output.cleanup.attempted,
                success: output.cleanup.success,
                reason: output.cleanup.reason,
                noteId: output.cleanup.noteId,
              }
            : null,
          manager: output.manager
            ? {
                total: output.manager.list?.total,
                actionControls: {
                  permission: output.manager.list?.hasPermissionSetting,
                  pin: output.manager.list?.hasPin,
                  edit: output.manager.list?.hasEdit,
                  delete: output.manager.list?.hasDelete,
                },
                searchFound: output.manager.search?.found,
                editLoaded: output.manager.edit?.loadedUpdatePage,
              }
            : null,
        },
        null,
        2,
      ),
    );
  }

  await context.close();
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
