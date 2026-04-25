package signature

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/playwright-community/playwright-go"

	"xhs-creator-cli/internal/config"
)

type Options struct {
	ConfigDir        string
	ProfileDir       string
	StorageStatePath string
	Headless         bool
	Timeout          time.Duration
}

type Runtime struct {
	pw         *playwright.Playwright
	browser    playwright.Browser
	browserCtx playwright.BrowserContext
	page       playwright.Page
	mu         sync.Mutex
	common     map[string]string
}

const defaultPublishURL = "https://creator.xiaohongshu.com/publish/publish?source=official"

func New(ctx context.Context, opts Options) (*Runtime, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 45 * time.Second
	}
	pw, err := playwright.Run()
	if err != nil {
		return nil, fmt.Errorf("启动 Playwright 签名运行时失败，请先安装 driver：go run github.com/playwright-community/playwright-go/cmd/playwright@v0.5700.1 --version: %w", err)
	}
	rt := &Runtime{pw: pw}
	if err := rt.launch(opts); err != nil {
		rt.Close()
		return nil, err
	}
	if err := rt.prepare(opts.Timeout); err != nil {
		rt.Close()
		return nil, err
	}
	return rt, nil
}

func (r *Runtime) launch(opts Options) error {
	timeoutMS := float64(opts.Timeout.Milliseconds())
	if config.ProfileAvailable(opts.ProfileDir) {
		baseOptions := playwright.BrowserTypeLaunchPersistentContextOptions{
			Headless:          playwright.Bool(opts.Headless),
			Viewport:          &playwright.Size{Width: 1440, Height: 980},
			Locale:            playwright.String("zh-CN"),
			TimezoneId:        playwright.String("Asia/Shanghai"),
			IgnoreHttpsErrors: playwright.Bool(true),
			Args:              []string{"--no-proxy-server"},
			Timeout:           playwright.Float(timeoutMS),
			UserAgent:         playwright.String(userAgent()),
		}
		chromeOptions := baseOptions
		chromeOptions.Channel = playwright.String("chrome")
		browserCtx, chromeErr := r.pw.Chromium.LaunchPersistentContext(opts.ProfileDir, chromeOptions)
		if chromeErr == nil {
			r.browserCtx = browserCtx
			return nil
		}
		browserCtx, chromiumErr := r.pw.Chromium.LaunchPersistentContext(opts.ProfileDir, baseOptions)
		if chromiumErr == nil {
			r.browserCtx = browserCtx
			return nil
		}
		return fmt.Errorf("启动签名 Chrome 失败: %v；Playwright Chromium 启动也失败: %w", chromeErr, chromiumErr)
	}
	if opts.StorageStatePath == "" {
		return fmt.Errorf("缺少登录态路径，请先执行 xhs login")
	}
	browser, err := r.pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Channel:  playwright.String("chrome"),
		Headless: playwright.Bool(opts.Headless),
		Args:     []string{"--no-proxy-server"},
		Timeout:  playwright.Float(timeoutMS),
	})
	if err != nil {
		browser, err = r.pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
			Headless: playwright.Bool(opts.Headless),
			Args:     []string{"--no-proxy-server"},
			Timeout:  playwright.Float(timeoutMS),
		})
		if err != nil {
			return fmt.Errorf("启动签名浏览器失败，请确认已安装 Chrome 或 Playwright Chromium: %w", err)
		}
	}
	r.browser = browser
	browserCtx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		StorageStatePath:  playwright.String(opts.StorageStatePath),
		Viewport:          &playwright.Size{Width: 1440, Height: 980},
		Locale:            playwright.String("zh-CN"),
		TimezoneId:        playwright.String("Asia/Shanghai"),
		IgnoreHttpsErrors: playwright.Bool(true),
		UserAgent:         playwright.String(userAgent()),
	})
	if err != nil {
		return err
	}
	r.browserCtx = browserCtx
	return nil
}

func (r *Runtime) prepare(timeout time.Duration) error {
	pages := r.browserCtx.Pages()
	var err error
	if len(pages) > 0 {
		r.page = pages[0]
	} else {
		r.page, err = r.browserCtx.NewPage()
		if err != nil {
			return err
		}
	}
	r.common = map[string]string{}
	r.page.OnRequest(func(request playwright.Request) {
		headers := request.Headers()
		r.mu.Lock()
		defer r.mu.Unlock()
		for key, value := range headers {
			switch strings.ToLower(key) {
			case "authorization":
				if value != "" {
					r.common["authorization"] = value
				}
			case "x-s-common":
				if value != "" {
					r.common["x-s-common"] = value
				}
			}
		}
	})
	timeoutMS := float64(timeout.Milliseconds())
	r.page.SetDefaultTimeout(timeoutMS)
	url := fmt.Sprintf("%s&xhs_cli_sign=%d", defaultPublishURL, time.Now().UnixMilli())
	if _, err := r.page.Goto(url, playwright.PageGotoOptions{
		WaitUntil: playwright.WaitUntilStateDomcontentloaded,
		Timeout:   playwright.Float(timeoutMS),
	}); err != nil {
		return fmt.Errorf("打开创作者发布页加载签名运行时失败: %w", err)
	}
	if _, err := r.page.WaitForFunction("() => typeof window._webmsxyw === 'function'", nil, playwright.PageWaitForFunctionOptions{
		Timeout: playwright.Float(timeoutMS),
	}); err != nil {
		return fmt.Errorf("等待 window._webmsxyw 签名入口失败: %w", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		ready := r.common["x-s-common"] != "" && r.common["authorization"] != ""
		r.mu.Unlock()
		if ready {
			break
		}
		r.page.WaitForTimeout(250)
	}
	return nil
}

func (r *Runtime) Sign(ctx context.Context, pathWithQuery string, body any) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bodyJSON := ""
	hasBody := body != nil
	switch v := body.(type) {
	case json.RawMessage:
		bodyJSON = string(v)
	case []byte:
		bodyJSON = string(v)
	case string:
		bodyJSON = v
	default:
		if hasBody {
			data, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			bodyJSON = string(data)
		}
	}
	value, err := r.page.Evaluate(`({ signPath, bodyJSON, hasBody }) => {
		if (typeof window._webmsxyw !== 'function') {
			throw new Error('window._webmsxyw is not available');
		}
		const body = hasBody ? JSON.parse(bodyJSON) : undefined;
		return window._webmsxyw(signPath, body || undefined);
	}`, map[string]any{"signPath": pathWithQuery, "bodyJSON": bodyJSON, "hasBody": hasBody})
	if err != nil {
		return nil, fmt.Errorf("生成小红书请求签名失败: %w", err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var temp map[string]any
	if err := json.Unmarshal(raw, &temp); err != nil {
		return nil, fmt.Errorf("解析签名结果失败: %w", err)
	}
	out := make(map[string]string, len(temp))
	for key, value := range temp {
		if key == "" || value == nil {
			continue
		}
		out[key] = fmt.Sprint(value)
	}
	r.mu.Lock()
	for key, value := range r.common {
		if value != "" {
			out[key] = value
		}
	}
	r.mu.Unlock()
	if !hasHeader(out, "x-s") || !hasHeader(out, "x-t") {
		return nil, fmt.Errorf("签名结果缺少 X-s 或 X-t")
	}
	return out, nil
}

func (r *Runtime) Close() error {
	var firstErr error
	if r.browserCtx != nil {
		if err := r.browserCtx.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if r.browser != nil {
		if err := r.browser.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if r.pw != nil {
		if err := r.pw.Stop(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func HeadlessFromEnv(defaultValue bool) bool {
	switch strings.TrimSpace(os.Getenv("XHS_HEADLESS")) {
	case "0", "false", "FALSE", "False":
		return false
	case "1", "true", "TRUE", "True":
		return true
	default:
		return defaultValue
	}
}

func hasHeader(headers map[string]string, name string) bool {
	for key, value := range headers {
		if strings.EqualFold(key, name) && value != "" {
			return true
		}
	}
	return false
}

func userAgent() string {
	return "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"
}

func init() {
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		_ = os.Unsetenv(key)
	}
}
