// Package wechatbot 实现腾讯微信 ClawBot（iLink Bot API）的最小 HTTP 客户端：
// 扫码登录、消息长轮询、文本回复、「正在输入」与上下线通知。
//
// 这里只做协议传输，不碰数据库；绑定凭证、游标与权限判断在 service/agent 中。
// 客户端可用 httptest 桩完整覆盖（SetTestBaseURL）。
package wechatbot

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultBaseURL 是 iLink 扫码登录的固定入口；登录成功后会返回该机器人实际使用的 baseurl。
const DefaultBaseURL = "https://ilinkai.weixin.qq.com"

// DefaultClientVersion 对齐腾讯 openclaw-weixin 的协议版本；可用环境变量覆盖。
const DefaultClientVersion = "3.0.0"

var (
	// ErrSessionExpired 表示 bot token 已失效（服务端 ret/errcode = -14），需要重新扫码绑定。
	ErrSessionExpired = errors.New("微信 Bot 凭证已失效，需要重新绑定")
	// ErrUnavailable 表示网络失败或上游 5xx。
	ErrUnavailable = errors.New("微信 Bot 服务暂时不可用")
	// ErrInvalidResponse 表示上游返回无法解析的响应。
	ErrInvalidResponse = errors.New("微信 Bot 服务返回了无法解析的响应")
)

// APIError 是上游返回的非 0 ret（-14 已单独归一为 ErrSessionExpired）。
type APIError struct {
	Ret int
	Op  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("微信 Bot 接口 %s 返回错误码 %d", e.Op, e.Ret)
}

// testBaseURL 供 __test__ 钩子把客户端指向本地桩服务（空值表示不覆盖）。
var testBaseURL atomic.Value

// SetTestBaseURL 设置测试桩地址；传空串清除。
func SetTestBaseURL(raw string) {
	testBaseURL.Store(strings.TrimRight(strings.TrimSpace(raw), "/"))
}

// TestBaseURL 返回当前测试桩地址（仅测试使用）。
func TestBaseURL() string {
	v, _ := testBaseURL.Load().(string)
	return v
}

// ResolveBaseURL 依次取测试桩、配置值、默认地址。
func ResolveBaseURL(configured string) string {
	if v := TestBaseURL(); v != "" {
		return v
	}
	if v := strings.TrimRight(strings.TrimSpace(configured), "/"); v != "" {
		return v
	}
	return DefaultBaseURL
}

// Client 是一个绑定的 iLink Bot 客户端。
type Client struct {
	baseURL string
	version string
	token   string
	http    *http.Client
}

// New 构造客户端；token 为空表示未登录（仅扫码接口可用），baseURL 为空回落到 DefaultBaseURL。
func New(token, baseURL, clientVersion string) *Client {
	version := strings.TrimSpace(clientVersion)
	if version == "" {
		version = DefaultClientVersion
	}
	return &Client{
		baseURL: ResolveBaseURL(baseURL),
		version: version,
		token:   strings.TrimSpace(token),
		// 扫码状态与 getupdates 都是 30~35 秒长轮询，HTTP 超时留在服务端超时之后。
		http: &http.Client{Timeout: 40 * time.Second},
	}
}

// BaseURL 返回客户端实际使用的 API 根地址。
func (c *Client) BaseURL() string { return c.baseURL }

// WithBaseURL 返回切换到指定根地址的副本（登录响应里的 baseurl 可能覆盖默认值）。
func (c *Client) WithBaseURL(raw string) *Client {
	next := *c
	next.baseURL = ResolveBaseURL(raw)
	return &next
}

type baseInfo struct {
	ChannelVersion string `json:"channel_version"`
	BotAgent       string `json:"bot_agent"`
}

func (c *Client) info() baseInfo {
	return baseInfo{
		ChannelVersion: c.version + "/electric-manager",
		BotAgent:       "ElectricalManager/" + c.version,
	}
}

// withInfo 给业务 POST 请求体注入 base_info。
func (c *Client) withInfo(body any) ([]byte, error) {
	payload := map[string]any{"base_info": c.info()}
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil, err
		}
		payload["base_info"] = c.info()
	}
	return json.Marshal(payload)
}

// newUIN 生成 X-WECHAT-UIN：随机 uint32 的十进制字符串再 base64。
func newUIN() string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	n := binary.BigEndian.Uint32(buf[:])
	return base64.StdEncoding.EncodeToString([]byte(strconv.FormatUint(uint64(n), 10)))
}

// clientVersionHeader 把 x.y.z 转成 0x00MMNNPP 的十进制字符串。
func clientVersionHeader(version string) string {
	var parts [3]int
	for i, part := range strings.Split(version, ".") {
		if i >= 3 {
			break
		}
		n, _ := strconv.Atoi(part)
		parts[i] = n
	}
	return strconv.Itoa(parts[0]<<16 | parts[1]<<8 | parts[2])
}

func (c *Client) setHeaders(req *http.Request, authorized bool) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("AuthorizationType", "ilink_bot_token")
	req.Header.Set("X-WECHAT-UIN", newUIN())
	req.Header.Set("iLink-App-Id", "bot")
	req.Header.Set("iLink-App-ClientVersion", clientVersionHeader(c.version))
	if authorized && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
}

// doJSON 发送一次 JSON 请求并解析通用 ret；业务响应结构体由调用方再次解码。
// includeInfo 为 true 时给 POST 请求体注入 base_info（扫码接口不需要）。
func (c *Client) doJSON(ctx context.Context, method, path string, query url.Values, body any, authorized, includeInfo bool) (json.RawMessage, error) {
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil || (method == http.MethodPost && includeInfo) {
		raw, err := c.encodeBody(body, includeInfo)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	c.setHeaders(req, authorized)
	resp, err := c.http.Do(req)
	if err != nil {
		// 同时保留 ctx 错误（超时 / 取消），供调用方区分「长轮询无变化」与真实网络故障。
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return nil, fmt.Errorf("%w: HTTP %d", ErrInvalidResponse, resp.StatusCode)
		}
		return nil, fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	var envelope struct {
		Ret     int `json:"ret"`
		Errcode int `json:"errcode"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	code := envelope.Ret
	if code == 0 {
		code = envelope.Errcode
	}
	if code == -14 {
		return nil, ErrSessionExpired
	}
	if code != 0 {
		return nil, &APIError{Ret: code, Op: strings.TrimPrefix(path, "/ilink/bot/")}
	}
	return data, nil
}

// encodeBody 生成 POST 请求体；includeInfo 为 true 时注入 base_info。
func (c *Client) encodeBody(body any, includeInfo bool) ([]byte, error) {
	if !includeInfo {
		if body == nil {
			return []byte("{}"), nil
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
		}
		return raw, nil
	}
	raw, err := c.withInfo(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	return raw, nil
}
