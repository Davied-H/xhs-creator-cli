#!/usr/bin/env node

import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const dataDir = resolveConfigDir();
const profileDir = path.join(dataDir, 'chrome-profile');
const sessionDir = path.join(dataDir, 'session');
const storageStatePath = path.join(sessionDir, 'storage-state.json');
const userPath = path.join(sessionDir, 'user.json');
const loginURL = 'https://creator.xiaohongshu.com/login';
const homeURL = 'https://creator.xiaohongshu.com';

const timeoutMs = Number(process.env.XHS_LOGIN_TIMEOUT_MS || 10 * 60 * 1000);
const headless = process.env.XHS_HEADLESS === '1';

function usage() {
  console.log(`xhs login

Usage:
  node scripts/xhs-login.mjs [--config-dir <dir>]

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
  await fs.mkdir(profileDir, { recursive: true, mode: 0o700 });
  await fs.mkdir(sessionDir, { recursive: true, mode: 0o700 });
}

async function launchContext() {
  return chromium.launchPersistentContext(profileDir, {
    channel: process.env.XHS_PLAYWRIGHT_CHANNEL || 'chrome',
    headless,
    viewport: { width: 1360, height: 920 },
    locale: 'zh-CN',
    timezoneId: 'Asia/Shanghai',
    ignoreHTTPSErrors: true,
    args: ['--no-proxy-server'],
  });
}

async function getProfile(page) {
  const result = await page.evaluate(async () => {
    const endpoints = [
      '/api/galaxy/creator/home/personal_info',
      '/api/galaxy/creator/home/user_info',
      '/api/galaxy/creator/user/info',
    ];
    const out = [];
    for (const endpoint of endpoints) {
      try {
        const res = await fetch(new URL(endpoint, location.origin).toString(), {
          credentials: 'include',
          headers: { accept: 'application/json, text/plain, */*' },
        });
        const text = await res.text();
        let body = null;
        try {
          body = JSON.parse(text);
        } catch {
          body = text.slice(0, 300);
        }
        out.push({ endpoint, status: res.status, body });
      } catch (error) {
        out.push({ endpoint, error: String(error?.message || error) });
      }
    }
    return out;
  });
  return result.find((item) => item.status === 200 && item.body && typeof item.body === 'object') || null;
}

function profileSummary(profileProbe) {
  const body = profileProbe?.body;
  const data = body?.data || body?.result || body;
  return {
    exportedAt: new Date().toISOString(),
    probeEndpoint: profileProbe?.endpoint || '',
    nickname: data?.nickname || data?.name || data?.userName || data?.user_name || '',
    userIdPresent: Boolean(data?.user_id || data?.userId || data?.id),
    storageStatePath,
    sourceProfileDir: profileDir,
  };
}

async function main() {
  await ensureDirs();
  const context = await launchContext();
  try {
    const page = context.pages()[0] || await context.newPage();
    page.setDefaultTimeout(30000);
    await page.goto(homeURL, { waitUntil: 'domcontentloaded', timeout: 45000 });

    let profile = await getProfile(page).catch(() => null);
    if (!profile) {
      console.log('当前未确认登录，已打开小红书创作者登录页。请在浏览器中完成登录。');
      await page.goto(loginURL, { waitUntil: 'domcontentloaded', timeout: 45000 });
      const deadline = Date.now() + timeoutMs;
      while (Date.now() < deadline) {
        await page.waitForTimeout(3000);
        profile = await getProfile(page).catch(() => null);
        if (profile) break;
        process.stdout.write('.');
      }
      console.log();
      if (!profile) throw new Error('等待登录超时，未能通过创作者账号接口确认登录态');
    }

    const state = await context.storageState({ path: storageStatePath });
    await fs.chmod(storageStatePath, 0o600).catch(() => {});
    const summary = profileSummary(profile);
    summary.cookieCount = state.cookies.length;
    await fs.writeFile(userPath, `${JSON.stringify(summary, null, 2)}\n`, { mode: 0o600 });
    console.log(JSON.stringify(summary, null, 2));
  } finally {
    await context.close();
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
