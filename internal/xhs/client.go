package xhs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"xhs-creator-cli/internal/config"
)

const (
	DefaultCreatorBaseURL = "https://creator.xiaohongshu.com"
	DefaultEdithBaseURL   = "https://edith.xiaohongshu.com"
)

type Client struct {
	CreatorBaseURL string
	EdithBaseURL   string
	HTTP           *http.Client
	State          *config.StorageState
	Signer         Signer
}

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Body       string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("小红书 API 错误 status=%d code=%s: %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("小红书 API 错误 status=%d code=%s", e.StatusCode, e.Code)
}

type RequestSpec struct {
	Name     string
	Method   string
	URL      string
	SignPath string
	Referer  string
	Origin   string
	Signed   bool
}

func NewClient(state *config.StorageState, signer Signer, timeout time.Duration) (*Client, error) {
	if state == nil {
		return nil, errors.New("缺少登录态，请先执行 xhs login")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		CreatorBaseURL: DefaultCreatorBaseURL,
		EdithBaseURL:   DefaultEdithBaseURL,
		HTTP: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				Proxy: nil,
			},
		},
		State:  state,
		Signer: signer,
	}, nil
}

func (c *Client) requestJSON(ctx context.Context, spec RequestSpec, payload any, out any) error {
	if c.HTTP == nil {
		c.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	if spec.Method == "" {
		if payload == nil {
			spec.Method = http.MethodGet
		} else {
			spec.Method = http.MethodPost
		}
	}
	var bodyReader io.Reader
	var bodyBytes []byte
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyBytes = data
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(ctx, spec.Method, spec.URL, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("User-Agent", userAgent())
	if spec.Referer != "" {
		req.Header.Set("Referer", spec.Referer)
	} else {
		req.Header.Set("Referer", DefaultCreatorBaseURL+"/")
	}
	if spec.Origin != "" {
		req.Header.Set("Origin", spec.Origin)
	} else if origin := requestOrigin(spec.URL); origin != "" {
		req.Header.Set("Origin", origin)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	}
	if c.State != nil {
		cookie, err := config.CookieHeaderForURL(c.State, spec.URL)
		if err != nil {
			return err
		}
		if cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
	}
	if spec.Signed {
		if c.Signer == nil {
			return fmt.Errorf("%s 需要签名运行时，请先执行 xhs login 并确认 Chrome 可用", spec.Name)
		}
		signPath := spec.SignPath
		if signPath == "" {
			signPath = pathWithQuery(spec.URL)
		}
		var signBody any
		if payload != nil {
			signBody = json.RawMessage(bodyBytes)
		}
		headers, err := c.Signer.Sign(ctx, signPath, signBody)
		if err != nil {
			return err
		}
		for key, value := range headers {
			if key == "" || value == "" {
				continue
			}
			req.Header.Set(key, value)
		}
	}

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{StatusCode: resp.StatusCode, Code: "HTTP", Message: safeBody(data), Body: safeBody(data)}
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return errors.New("小红书 API 返回空响应")
	}
	if err := checkBusinessError(resp.StatusCode, data); err != nil {
		return err
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("解析响应 JSON 失败: %w", err)
	}
	return nil
}

func checkBusinessError(status int, data []byte) error {
	var meta struct {
		Code    any    `json:"code"`
		Result  any    `json:"result"`
		Success *bool  `json:"success"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return fmt.Errorf("解析响应 JSON 失败: %w", err)
	}
	message := meta.Message
	if message == "" {
		message = meta.Msg
	}
	if meta.Success != nil && !*meta.Success {
		return &APIError{StatusCode: status, Code: codeString(meta.Code), Message: message, Body: safeBody(data)}
	}
	if code, ok := codeAsInt(meta.Code); ok && code != 0 {
		return &APIError{StatusCode: status, Code: fmt.Sprint(code), Message: message, Body: safeBody(data)}
	}
	if result, ok := codeAsInt(meta.Result); ok && result != 0 {
		return &APIError{StatusCode: status, Code: fmt.Sprint(result), Message: message, Body: safeBody(data)}
	}
	return nil
}

func requestOrigin(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func pathWithQuery(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if u.RawQuery == "" {
		return u.EscapedPath()
	}
	return u.EscapedPath() + "?" + u.RawQuery
}

func codeAsInt(value any) (int, bool) {
	switch v := value.(type) {
	case nil:
		return 0, false
	case float64:
		return int(v), true
	case int:
		return v, true
	case string:
		var n int
		if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

func codeString(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}

func safeBody(data []byte) string {
	text := RedactSensitive(strings.TrimSpace(string(data)))
	if len(text) > 500 {
		return text[:500] + "..."
	}
	return text
}

func userAgent() string {
	return "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/147.0.0.0 Safari/537.36"
}
