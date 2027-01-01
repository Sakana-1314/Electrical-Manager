// Package wechatbot 实现腾讯微信 ClawBot（iLink Bot API）的最小 HTTP 客户端：
// 扫码登录、消息长轮询、文本回复、「正在输入」与上下线通知。
//
// 协议细节对齐 @tencent-weixin/openclaw-weixin 与 wong2/weixin-agent-sdk 的实现：
// 每个请求都带 base_info 与 iLink-App-* 头，POST 另带 AuthorizationType / X-WECHAT-UIN；
// 扫码确认的凭证在状态响应顶层；getupdates 按服务端建议的时长长轮询，客户端超时按空批次处理。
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
	"encoding/hex"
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

// DefaultBaseURL 是 iLink 扫码登录的固定入口；登录成功后可能返回该机器人实际使用的 baseurl。
const DefaultBaseURL = "https://ilinkai.weixin.qq.com"

// DefaultClientVersion 是本通道实现的版本（x.y.z），用于 channel_version 与 iLink-App-ClientVersion；可用环境变量覆盖。
const DefaultClientVersion = "3.0.0"

// DefaultBotType 是 get_bot_qrcode / get_qrcode_status 的固定 bot_type。
const DefaultBotType = "3"

// 各接口的客户端超时（与腾讯客户端一致）：长轮询 35 秒、发消息 15 秒、轻量请求 10 秒。
const (
	DefaultLongPollTimeout = 35 * time.Second
	MaxLongPollTimeout     = 40 * time.Second
	defaultSendTimeout     = 15 * time.Second
	defaultConfigTimeout   = 10 * time.Second
)

// ErrSessionExpired 表示 bot token 已失效（服务端 ret/errcode = -14），需要重新扫码绑定。
var ErrSessionExpired = errors.New("微信 Bot 凭证已失效，需要重新绑定")

// ErrContextTokenRequired 表示发送时缺少会话 context_token：没有它消息无法关联到会话，上游会拒绝。
var ErrContextTokenRequired = errors.New("缺少 context_token，无法发送微信消息")

var (
	// ErrUnavailable 表示网络失败或上游 5xx。
	ErrUnavailable = errors.New("微信 Bot 服务暂时不可用")
	// ErrInvalidResponse 表示上游返回无法解析的响应。
	ErrInvalidResponse = errors.New("微信 Bot 服务返回了无法解析的响应")
)

// APIError 是上游返回的非 0 ret / errcode（-14 已单独归一为 ErrSessionExpired）。
type APIError struct {
	Ret    int
	Errmsg string
	Op     string
}

func (e *APIError) Error() string {
	if e.Errmsg == "" {
		return fmt.Sprintf("微信 Bot 接口 %s 返回错误码 %d", e.Op, e.Ret)
	}
	return fmt.Sprintf("微信 Bot 接口 %s 返回错误码 %d：%s", e.Op, e.Ret, e.Errmsg)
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
		// 每个请求由 ctx 设置各自的超时（见 requestOpts）；这里只是兜底，必须大于最长长轮询。
		http: &http.Client{Timeout: MaxLongPollTimeout + 20*time.Second},
	}
}

// BaseURL 返回客户端实际使用的 API 根地址。
func (c *Client) BaseURL() string { return c.baseURL }

// WithBaseURL 返回切换到指定根地址的副本（登录响应里的 baseurl / IDC 重定向会覆盖默认值）。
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

// setCommonHeaders 设置 GET / POST 共享的应用头。
func (c *Client) setCommonHeaders(req *http.Request) {
	req.Header.Set("iLink-App-Id", "bot")
	req.Header.Set("iLink-App-ClientVersion", clientVersionHeader(c.version))
}

// setPOSTHeaders 在公共头之上补 POST 所需的头与 Bearer 令牌。
func (c *Client) setPOSTHeaders(req *http.Request, authorized bool) {
	c.setCommonHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("AuthorizationType", "ilink_bot_token")
	req.Header.Set("X-WECHAT-UIN", newUIN())
	if authorized && c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
}

// requestOpts 描述一次请求的鉴权、base_info 与超时。
type requestOpts struct {
	authorized  bool
	includeInfo bool
	timeout     time.Duration
}

// doJSON 发送一次 JSON 请求并解析通用 ret；业务响应结构体由调用方再次解码。
// GET 只带公共应用头（与腾讯客户端一致）；POST 带 AuthorizationType / X-WECHAT-UIN，includeInfo 时注入 base_info。
// timeout 是本次请求的客户端超时；调用方 ctx 更早到期时以 ctx 为准。
func (c *Client) doJSON(ctx context.Context, method, path string, query url.Values, body any, opts requestOpts) (json.RawMessage, error) {
	if opts.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.timeout)
		defer cancel()
	}
	target := c.baseURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if method == http.MethodPost {
		raw, err := c.encodeBody(body, opts.includeInfo)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if method == http.MethodPost {
		c.setPOSTHeaders(req, opts.authorized)
	} else {
		c.setCommonHeaders(req)
	}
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
		Ret     int    `json:"ret"`
		Errcode int    `json:"errcode"`
		Errmsg  string `json:"errmsg"`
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
		return nil, &APIError{Ret: code, Errmsg: envelope.Errmsg, Op: strings.TrimPrefix(path, "/ilink/bot/")}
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

// newClientID 生成发送消息用的 client_id（时间戳 + 随机十六进制，与腾讯客户端同格式）。
func newClientID() string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	return "electrical-manager:" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "-" + hex.EncodeToString(buf[:])
}
