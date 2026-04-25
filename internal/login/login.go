package login

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/playwright-community/playwright-go"

	"xhs-creator-cli/internal/config"
)

type Options struct {
	ConfigDir string
	Headless  bool
	Timeout   time.Duration
	Stdout    io.Writer
}

type profileProbe struct {
	Endpoint        string `json:"endpoint"`
	Status          int    `json:"status"`
	Nickname        string `json:"nickname"`
	Role            string `json:"role"`
	UserIDPresent   bool   `json:"userIdPresent"`
	PermissionCount int    `json:"permissionCount"`
	Error           string `json:"error,omitempty"`
}

const (
	installPlaywrightDriverCommand  = "go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5700.1 --version"
	installPlaywrightBrowserCommand = "go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5700.1 install chromium"
)

func Run(ctx context.Context, opts Options) (*config.UserInfo, error) {
	paths, err := config.Resolve(opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	if err := config.EnsureDirs(paths); err != nil {
		return nil, err
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Minute
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}

	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("启动 Playwright 失败，请先安装 driver：%s: %w", installPlaywrightDriverCommand, err)
	}
	defer pw.Stop()

	browserCtx, err := launchBrowserContext(pw, paths.ProfileDir, opts.Headless, opts.Timeout)
	if err != nil {
		return nil, err
	}
	defer browserCtx.Close()

	pages := browserCtx.Pages()
	var page playwright.Page
	if len(pages) > 0 {
		page = pages[0]
	} else {
		page, err = browserCtx.NewPage()
		if err != nil {
			return nil, err
		}
	}
	page.SetDefaultTimeout(30000)
	if _, err := page.Goto("https://creator.xiaohongshu.com", playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(45000),
	}); err != nil {
		return nil, fmt.Errorf("打开小红书创作者平台失败: %w", err)
	}

	probe, err := getProfile(page)
	if err != nil {
		return nil, err
	}
	if !probe.UserIDPresent {
		fmt.Fprintln(opts.Stdout, "当前未确认登录，已打开小红书创作者登录页。请在浏览器中完成登录。")
		if _, err := page.Goto("https://creator.xiaohongshu.com/login", playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(45000),
		}); err != nil {
			return nil, fmt.Errorf("打开小红书登录页失败: %w", err)
		}
		probe, err = waitForLogin(ctx, page, opts.Timeout, opts.Stdout)
		if err != nil {
			return nil, err
		}
	} else {
		fmt.Fprintf(opts.Stdout, "已复用登录态：%s\n", probe.Nickname)
	}

	if _, err := browserCtx.StorageState(paths.StorageStatePath); err != nil {
		return nil, fmt.Errorf("保存 Playwright 登录态失败: %w", err)
	}
	if err := config.HardenSessionFile(paths.StorageStatePath); err != nil {
		return nil, err
	}
	state, err := config.LoadStorageState(paths.StorageStatePath)
	if err != nil {
		return nil, err
	}
	info := config.UserInfo{
		ExportedAt:       time.Now().Format(time.RFC3339),
		ProbeEndpoint:    probe.Endpoint,
		Nickname:         probe.Nickname,
		Role:             probe.Role,
		UserIDPresent:    probe.UserIDPresent,
		PermissionCount:  probe.PermissionCount,
		CookieCount:      len(state.Cookies),
		StorageStatePath: paths.StorageStatePath,
		SourceProfileDir: paths.ProfileDir,
	}
	if err := config.WriteUserInfo(paths.UserPath, info); err != nil {
		return nil, fmt.Errorf("写入用户信息失败: %w", err)
	}
	return &info, nil
}

func launchBrowserContext(pw *playwright.Playwright, profileDir string, headless bool, timeout time.Duration) (playwright.BrowserContext, error) {
	timeoutMS := float64(timeout.Milliseconds())
	baseOptions := playwright.BrowserTypeLaunchPersistentContextOptions{
		Headless:          playwright.Bool(headless),
		Viewport:          &playwright.Size{Width: 1360, Height: 920},
		Locale:            playwright.String("zh-CN"),
		TimezoneId:        playwright.String("Asia/Shanghai"),
		IgnoreHttpsErrors: playwright.Bool(true),
		Args:              []string{"--no-proxy-server"},
		Timeout:           playwright.Float(timeoutMS),
		UserAgent:         playwright.String("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	}
	chromeOptions := baseOptions
	chromeOptions.Channel = playwright.String("chrome")
	browserCtx, chromeErr := pw.Chromium.LaunchPersistentContext(profileDir, chromeOptions)
	if chromeErr == nil {
		return browserCtx, nil
	}
	browserCtx, chromiumErr := pw.Chromium.LaunchPersistentContext(profileDir, baseOptions)
	if chromiumErr == nil {
		return browserCtx, nil
	}
	return nil, fmt.Errorf("启动 Chrome 失败: %v。请安装 Chrome，或运行 %q 安装 Playwright Chromium；Playwright Chromium 启动也失败: %w", chromeErr, installPlaywrightBrowserCommand, chromiumErr)
}

func getProfile(page playwright.Page) (*profileProbe, error) {
	value, err := page.Evaluate(`async () => {
		const endpoints = [
			'/api/galaxy/user/info',
			'/api/galaxy/creator/home/personal_info',
			'/api/galaxy/creator/home/user_info',
			'/api/galaxy/creator/user/info',
		];
		for (const endpoint of endpoints) {
			try {
				const res = await fetch(new URL(endpoint, location.origin).toString(), {
					credentials: 'include',
					headers: { accept: 'application/json, text/plain, */*' },
				});
				const text = await res.text();
				let body = null;
				try { body = JSON.parse(text); } catch { body = null; }
				const data = body?.data || body?.result || body || {};
				const nickname = data.nickname || data.name || data.userName || data.user_name || '';
				const role = data.role || '';
				const userIdPresent = Boolean(data.user_id || data.userId || data.id || data.redId || data.red_num);
				if (res.status === 200 && body && typeof body === 'object' && (body.success === true || body.code === 0 || userIdPresent)) {
					return {
						endpoint,
						status: res.status,
						nickname,
						role,
						userIdPresent,
						permissionCount: Array.isArray(data.permissions) ? data.permissions.length : 0,
					};
				}
			} catch (error) {
				// Try next endpoint.
			}
		}
		return { endpoint: '', status: 0, nickname: '', role: '', userIdPresent: false, permissionCount: 0 };
	}`)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var out profileProbe
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func waitForLogin(ctx context.Context, page playwright.Page, timeout time.Duration, stdout io.Writer) (*profileProbe, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	var latest *profileProbe
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			status := 0
			if latest != nil {
				status = latest.Status
			}
			return nil, fmt.Errorf("等待登录超时，最后账号接口状态：%d", status)
		case <-ticker.C:
			probe, err := getProfile(page)
			if err != nil {
				return nil, err
			}
			latest = probe
			if probe.UserIDPresent {
				fmt.Fprintln(stdout)
				return probe, nil
			}
			fmt.Fprint(stdout, ".")
		}
	}
}

func init() {
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		_ = os.Unsetenv(key)
	}
}
