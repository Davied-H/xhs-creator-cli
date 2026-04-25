#!/usr/bin/env node

import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = resolveConfigDir();
const profileDir = path.join(dataDir, 'chrome-profile');
const exploreDir = path.join(dataDir, 'explore');
const sessionDir = path.join(dataDir, 'session');
const storageStatePath = path.join(sessionDir, 'storage-state.json');
const publishURL = process.env.XHS_PUBLISH_URL || 'https://creator.xiaohongshu.com/publish/publish?source=official';
const headless = process.env.XHS_HEADLESS === '1';
const durationMs = Number(process.env.XHS_EXPLORE_DURATION_MS || 180000);
const testImage = process.env.XHS_TEST_IMAGE || '';
const testTitle = process.env.XHS_TEST_TITLE || `xhs-api-test-${Date.now()}`;
const testContent = process.env.XHS_TEST_CONTENT || '小红书创作者平台 API 探索测试内容。';
const dryRun = process.env.XHS_DRY_RUN !== '0';

const sensitiveHeaders = new Set([
  'authorization',
  'cookie',
  'set-cookie',
  'x-s',
  'x-t',
  'x-s-common',
  'x-b3-traceid',
]);

function usage() {
  console.log(`xhs explore publish

Usage:
  node scripts/xhs-explore-publish-api.mjs [--config-dir <dir>]

Options:
  --config-dir <dir>  配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli
  --help             显示帮助
`);
}

function resolveConfigDir() {
  const args = process.argv.slice(2);
  let configDir = process.env.XHS_CONFIG_DIR || '';
  for (let i = 0; i < args.length; i += 1) {
    const arg = args[i];
    if (arg === '--help' || arg === '-h') {
      usage();
      process.exit(0);
    }
    if (arg === '--config-dir') {
      configDir = args[++i] || '';
      continue;
    }
    throw new Error(`未知参数：${arg}`);
  }
  if (!configDir) {
    configDir = path.join(process.env.XDG_CONFIG_HOME || path.join(os.homedir(), '.config'), 'xhs-creator-cli');
  }
  return path.resolve(configDir);
}

async function ensureDirs() {
  await fs.mkdir(exploreDir, { recursive: true, mode: 0o700 });
  await fs.mkdir(sessionDir, { recursive: true, mode: 0o700 });
}

function redactHeaders(headers = {}) {
  const out = {};
  for (const [key, value] of Object.entries(headers)) {
    if (sensitiveHeaders.has(key.toLowerCase())) {
      out[key] = '<redacted>';
    } else {
      out[key] = value;
    }
  }
  return out;
}

function redactText(text) {
  if (!text) return text;
  return String(text)
    .replace(/(web_session|a1|webId|gid|access-token|access_token|token|csrf|xsec_token|xsec_source)[=:]"?[^"&\s,}]+/gi, '$1=<redacted>')
    .replace(/(cookie|authorization):\s*[^\\n]+/gi, '$1: <redacted>')
    .slice(0, 4000);
}

function maybeJSON(text) {
  if (!text) return null;
  try {
    return JSON.parse(text);
  } catch {
    return null;
  }
}

function summarizePayload(raw) {
  if (!raw) return { type: 'empty' };
  const json = maybeJSON(raw);
  if (json && typeof json === 'object') {
    return {
      type: 'json',
      keys: Object.keys(json),
      redactedSample: redactText(JSON.stringify(json)).slice(0, 2000),
    };
  }
  if (raw.includes('Content-Disposition: form-data') || raw.includes('------WebKitFormBoundary')) {
    const names = [...raw.matchAll(/name="([^"]+)"/g)].map((m) => m[1]);
    return { type: 'multipart', fields: [...new Set(names)] };
  }
  const params = new URLSearchParams(raw);
  if ([...params.keys()].length > 0) {
    return { type: 'form', keys: [...params.keys()], redactedSample: redactText(raw).slice(0, 2000) };
  }
  return { type: 'text', redactedSample: redactText(raw).slice(0, 2000) };
}

function isInterestingURL(rawURL) {
  try {
    const url = new URL(rawURL);
    return (
      url.hostname.includes('xiaohongshu.com') ||
      url.hostname.includes('xhscdn.com') ||
      url.hostname.includes('sns-img') ||
      url.hostname.includes('sns-video')
    );
  } catch {
    return false;
  }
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

async function injectHooks(page) {
  await page.addInitScript(() => {
    window.__xhsApiExplore = [];
    const push = (entry) => {
      window.__xhsApiExplore.push({
        at: new Date().toISOString(),
        ...entry,
      });
      if (window.__xhsApiExplore.length > 500) window.__xhsApiExplore.shift();
    };

    const originalFetch = window.fetch;
    window.fetch = async (...args) => {
      const input = args[0];
      const init = args[1] || {};
      const url = typeof input === 'string' ? input : input?.url;
      const method = init.method || input?.method || 'GET';
      const body = typeof init.body === 'string' ? init.body : init.body ? `[${init.body.constructor?.name || 'body'}]` : '';
      try {
        const res = await originalFetch(...args);
        push({ kind: 'fetch', url, method, status: res.status, requestBody: body });
        return res;
      } catch (error) {
        push({ kind: 'fetch', url, method, error: String(error?.message || error), requestBody: body });
        throw error;
      }
    };

    const originalOpen = XMLHttpRequest.prototype.open;
    const originalSend = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open = function patchedOpen(method, url, ...rest) {
      this.__xhsExploreMethod = method;
      this.__xhsExploreURL = url;
      return originalOpen.call(this, method, url, ...rest);
    };
    XMLHttpRequest.prototype.send = function patchedSend(body) {
      const method = this.__xhsExploreMethod || 'GET';
      const url = this.__xhsExploreURL || '';
      const requestBody = typeof body === 'string' ? body : body ? `[${body.constructor?.name || 'body'}]` : '';
      this.addEventListener('loadend', () => {
        push({ kind: 'xhr', url, method, status: this.status, requestBody });
      });
      return originalSend.call(this, body);
    };
  });
}

async function fillDraftBestEffort(page) {
  const result = {
    attempted: false,
    imageUploaded: false,
    titleFilled: false,
    contentFilled: false,
    errors: [],
  };
  if (!testImage) return result;
  result.attempted = true;

  try {
    const fileInputs = await page.locator('input[type="file"]').all();
    if (fileInputs.length > 0) {
      await fileInputs[0].setInputFiles(testImage);
      result.imageUploaded = true;
      await page.waitForTimeout(8000);
    } else {
      result.errors.push('未找到 input[type=file]');
    }
  } catch (error) {
    result.errors.push(`上传图片失败: ${error.message}`);
  }

  const titleSelectors = [
    'input[placeholder*="标题"]',
    'textarea[placeholder*="标题"]',
    '[contenteditable="true"][data-placeholder*="标题"]',
    '[contenteditable="true"]:near(:text("标题"))',
  ];
  for (const selector of titleSelectors) {
    try {
      const locator = page.locator(selector).first();
      if (await locator.count()) {
        await locator.fill(testTitle).catch(async () => {
          await locator.click();
          await page.keyboard.type(testTitle);
        });
        result.titleFilled = true;
        break;
      }
    } catch {
      // try next selector
    }
  }

  const contentSelectors = [
    'textarea[placeholder*="正文"]',
    'textarea[placeholder*="描述"]',
    '[contenteditable="true"][data-placeholder*="正文"]',
    '[contenteditable="true"][placeholder*="正文"]',
    '[contenteditable="true"]',
  ];
  for (const selector of contentSelectors) {
    try {
      const locator = page.locator(selector).last();
      if (await locator.count()) {
        await locator.fill(testContent).catch(async () => {
          await locator.click();
          await page.keyboard.type(testContent);
        });
        result.contentFilled = true;
        break;
      }
    } catch {
      // try next selector
    }
  }

  return result;
}

async function dumpDOMSnapshot(page) {
  return page.evaluate(() => {
    const pick = (el) => ({
      tag: el.tagName,
      text: (el.innerText || el.textContent || '').trim().slice(0, 120),
      placeholder: el.getAttribute('placeholder') || '',
      type: el.getAttribute('type') || '',
      role: el.getAttribute('role') || '',
      aria: el.getAttribute('aria-label') || '',
      cls: String(el.className || '').slice(0, 200),
      id: el.id || '',
    });
    return {
      href: location.href,
      title: document.title,
      bodyText: document.body.innerText.slice(0, 4000),
      nodes: [...document.querySelectorAll('input, textarea, [contenteditable="true"], button, [role="textbox"], [class*="upload"], [class*="title"], [class*="editor"]')]
        .slice(0, 160)
        .map(pick),
    };
  });
}

async function main() {
  await ensureDirs();
  const context = await launchContext();
  const records = [];
  const responses = [];
  try {
    const page = context.pages()[0] || await context.newPage();
    await injectHooks(page);
    page.setDefaultTimeout(30000);

    page.on('request', (request) => {
      const url = request.url();
      if (!isInterestingURL(url)) return;
      records.push({
        at: new Date().toISOString(),
        type: 'request',
        method: request.method(),
        url,
        resourceType: request.resourceType(),
        headers: redactHeaders(request.headers()),
        payload: summarizePayload(request.postData() || ''),
      });
    });

    page.on('response', async (response) => {
      const url = response.url();
      if (!isInterestingURL(url)) return;
      const request = response.request();
      const item = {
        at: new Date().toISOString(),
        type: 'response',
        method: request.method(),
        url,
        status: response.status(),
        headers: redactHeaders(response.headers()),
      };
      const ctype = response.headers()['content-type'] || '';
      if (ctype.includes('application/json') || url.includes('/api/')) {
        try {
          item.bodySample = redactText(await response.text());
        } catch (error) {
          item.bodyError = String(error?.message || error);
        }
      }
      responses.push(item);
    });

    await page.goto(publishURL, { waitUntil: 'domcontentloaded', timeout: 60000 });
    await page.waitForTimeout(5000);
    const fillResult = await fillDraftBestEffort(page);
    if (dryRun) {
      console.log('DRY RUN: 不会点击发布。请在打开的浏览器中手动上传/填写/保存草稿或发布，脚本会继续抓取网络请求。');
    } else {
      console.log('XHS_DRY_RUN=0 已设置，但脚本当前仍不会自动点击最终发布按钮；请手动确认发布。');
    }

    await page.waitForTimeout(durationMs);
    const hookRecords = await page.evaluate(() => window.__xhsApiExplore || []).catch(() => []);
    const dom = await dumpDOMSnapshot(page).catch((error) => ({ error: String(error?.message || error) }));
    const out = {
      generatedAt: new Date().toISOString(),
      publishURL,
      dryRun,
      fillResult,
      dom,
      network: {
        requests: records,
        responses,
        injectedHooks: hookRecords.map((item) => ({ ...item, requestBody: redactText(item.requestBody || '') })),
      },
    };
    const outPath = path.join(exploreDir, `xhs-publish-api-${new Date().toISOString().replace(/[:.]/g, '-')}.json`);
    await fs.writeFile(outPath, `${JSON.stringify(out, null, 2)}\n`, { mode: 0o600 });
    console.log(outPath);
  } finally {
    await context.storageState({ path: storageStatePath }).catch(() => {});
    await context.close();
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
