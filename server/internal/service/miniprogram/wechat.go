// Package miniprogram 对应原 services/mini_program_service.py：微信登录（code2session）、
// 小程序用户建档 / 合并 / 审核、小程序码生成（getwxacodeunlimit），以及小程序端的出库与各类只读查询。
package miniprogram

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
)

// ---------------- 微信凭证（对应 core/wechat.py） ----------------

func splitConfigured(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// ConfiguredWechatAppIDs 对应 configured_wechat_app_ids：去重保序的已配置 AppID 列表。
func ConfiguredWechatAppIDs() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range splitConfigured(config.S.WechatMiniProgramAppID) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// GetWechatCredentials 对应 get_wechat_credentials(app_id)：appID 为空取第一个已配置的小程序。
func GetWechatCredentials(appID string) (string, string, error) {
	appIDs := splitConfigured(config.S.WechatMiniProgramAppID)
	secrets := splitConfigured(config.S.WechatMiniProgramAppSecret)
	unique := map[string]bool{}
	for _, id := range appIDs {
		unique[id] = true
	}
	if len(appIDs) == 0 || len(appIDs) != len(secrets) || len(appIDs) != len(unique) {
		return "", "", apperr.New("WECHAT_CONFIGURATION_INVALID", "微信小程序 AppID 与 AppSecret 配置无效").
			WithStatus(503).
			WithDetails(apperr.D{"app_id_count": len(appIDs), "app_secret_count": len(secrets)})
	}
	effective := appID
	if effective == "" {
		effective = appIDs[0]
	}
	for i, id := range appIDs {
		if id == effective {
			return effective, secrets[i], nil
		}
	}
	var detail any
	if effective != "" {
		detail = effective
	}
	return "", "", apperr.New("WECHAT_NOT_CONFIGURED", "当前微信小程序登录尚未配置").
		WithStatus(503).
		WithDetails(apperr.D{"app_id": detail})
}

// ---------------- 微信接口根地址与 Redis 缓存 ----------------

const materialCodeTTL = 7 * 24 * time.Hour

var (
	apiBaseMu       sync.RWMutex
	apiBaseOverride string

	// 与 Python httpx.AsyncClient(timeout=5/10) 一致。
	authClient = &http.Client{Timeout: 5 * time.Second}
	codeClient = &http.Client{Timeout: 10 * time.Second}
)

type codeKey struct{ uuid, env, appID string }

func wechatAPIBase() string {
	apiBaseMu.RLock()
	override := apiBaseOverride
	apiBaseMu.RUnlock()
	if override != "" {
		return override
	}
	return config.S.WechatAPIBase
}

// SetTestWechatAPIBase 仅供 APP_TEST_HOOKS 测试钩子使用：把微信接口改投到本地桩服务（空串恢复配置值），
// 并清空 access_token 与小程序码缓存，避免用例之间互相影响。
func SetTestWechatAPIBase(base string) {
	apiBaseMu.Lock()
	apiBaseOverride = strings.TrimRight(base, "/")
	apiBaseMu.Unlock()
	ResetCaches()
}

// ResetCaches 清空 Redis 里的 access_token 与小程序码缓存（测试用）。
func ResetCaches() {
	if !redisx.Ready() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = redisx.Default.DeleteByPattern(ctx, redisx.Key("wechat", "*"))
}

func wechatTokenKey(appID string) string { return redisx.Key("wechat", "token", appID) }
func wechatTokenLockKey(appID string) string {
	return redisx.Key("lock", "wechat", "token", appID)
}

func wechatCodeLockKey(key codeKey) string {
	return redisx.Key("lock", "wechat", "code", codeKeyHash(key))
}

// codeKeyHash 把 (uuid, env, app_id) 压成短键，避免 Redis key 过长。
func codeKeyHash(key codeKey) string {
	sum := sha256.Sum256([]byte(key.uuid + "|" + key.env + "|" + key.appID))
	return hex.EncodeToString(sum[:16])
}

func wechatCodeKey(key codeKey) string {
	return redisx.Key("wechat", "code", codeKeyHash(key))
}

// ---------------- 微信接口调用 ----------------

// getJSON 发 GET 请求并解析 JSON；ok=false 表示网络错误 / 非 2xx / 非法 JSON（httpx.HTTPError 或 ValueError）。
func getJSON(ctx context.Context, client *http.Client, path string, params url.Values) (any, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wechatAPIBase()+path+"?"+params.Encode(), nil)
	if err != nil {
		return nil, false
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, false
	}
	payload, err := decodeJSON(body)
	if err != nil {
		return nil, false
	}
	return payload, true
}

func decodeJSON(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var payload any
	if err := dec.Decode(&payload); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("extra data")
	}
	return payload, nil
}

// asObject 对应 payload.get(...)：非 dict 时 Python 抛 AttributeError（500），这里同样返回普通错误。
func asObject(payload any) (map[string]any, error) {
	obj, ok := payload.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("微信接口返回的 JSON 不是对象: %T", payload)
	}
	return obj, nil
}

// pyTruthy 复刻 Python 的真值判断（JSON 值）。
func pyTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case float64:
		return x != 0
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// ExchangeWechatCode 对应 exchange_wechat_code(code, app_id)：用 wx.login 的临时 code 换 openid，
// 返回实际使用的 AppID 与 openid。appID 为空时用第一个已配置的小程序。
func ExchangeWechatCode(ctx context.Context, code, appID string) (string, string, error) {
	effectiveAppID, appSecret, err := GetWechatCredentials(appID)
	if err != nil {
		return "", "", err
	}
	params := url.Values{}
	params.Set("appid", effectiveAppID)
	params.Set("secret", appSecret)
	params.Set("js_code", code)
	params.Set("grant_type", "authorization_code")
	raw, ok := getJSON(ctx, authClient, "/sns/jscode2session", params)
	if !ok {
		return "", "", apperr.New("WECHAT_AUTH_UNAVAILABLE", "微信登录服务暂时不可用，请稍后重试").WithStatus(503)
	}
	payload, err := asObject(raw)
	if err != nil {
		return "", "", err
	}
	if pyTruthy(payload["errcode"]) {
		return "", "", apperr.New("WECHAT_AUTH_FAILED", "微信登录凭证无效，请重试").
			WithStatus(401).
			WithDetails(apperr.D{"wechat_errcode": payload["errcode"]})
	}
	openid, _ := payload["openid"].(string)
	if openid == "" {
		return "", "", apperr.New("WECHAT_AUTH_INVALID_RESPONSE", "微信登录服务返回异常").WithStatus(502)
	}
	return effectiveAppID, openid, nil
}

func cachedAccessToken(ctx context.Context, appID string) (string, bool) {
	if !redisx.Ready() {
		return "", false
	}
	token, ok, err := redisx.Default.Get(ctx, wechatTokenKey(appID))
	if err != nil || !ok {
		return "", false
	}
	return token, true
}

// waitCachedAccessToken 在另一个实例正在刷新 token 时短暂轮询缓存，避免并发重复换取。
func waitCachedAccessToken(ctx context.Context, appID string, timeout time.Duration) (string, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if token, ok := cachedAccessToken(ctx, appID); ok {
			return token, true
		}
		if time.Now().After(deadline) {
			return "", false
		}
		select {
		case <-ctx.Done():
			return "", false
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// pyInt 复刻 int(value)（JSON 值）：数字截断、数字字符串解析、布尔 0/1；其它类型报错（Python 抛异常 → 500）。
func pyInt(v any) (int64, error) {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, nil
		}
		f, err := x.Float64()
		if err != nil {
			return 0, err
		}
		return int64(f), nil
	case float64:
		return int64(x), nil
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(strings.ReplaceAll(x, "_", "")), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid literal for int(): %q", x)
		}
		return n, nil
	}
	return 0, fmt.Errorf("int() argument must be a string or a number, not %T", v)
}

// getWechatAccessToken 对应 _get_wechat_access_token(app_id)：按 AppID 缓存，提前 5 分钟（至少 60 秒）过期。
func getWechatAccessToken(ctx context.Context, appID string) (string, error) {
	effectiveAppID, appSecret, err := GetWechatCredentials(appID)
	if err != nil {
		return "", err
	}
	if token, ok := cachedAccessToken(ctx, effectiveAppID); ok {
		return token, nil
	}

	// 用 Redis 锁串行化换取：多副本只有一个实例真正调微信，其余实例等它写缓存。
	if redisx.Ready() {
		lock, ok, lockErr := redisx.Default.TryLock(ctx, wechatTokenLockKey(effectiveAppID), 15*time.Second)
		if lockErr == nil && ok {
			defer func() { _ = lock.Release(context.WithoutCancel(ctx)) }()
			if token, ok := cachedAccessToken(ctx, effectiveAppID); ok {
				return token, nil
			}
			return fetchAndCacheAccessToken(ctx, effectiveAppID, appSecret)
		}
		if token, ok := waitCachedAccessToken(ctx, effectiveAppID, 3*time.Second); ok {
			return token, nil
		}
	}
	// Redis 不可用或等待超时：兜底直连（可能产生一次重复换取，但不阻断登录 / 小程序码）。
	return fetchAndCacheAccessToken(ctx, effectiveAppID, appSecret)
}

func fetchAndCacheAccessToken(ctx context.Context, appID, appSecret string) (string, error) {
	params := url.Values{}
	params.Set("grant_type", "client_credential")
	params.Set("appid", appID)
	params.Set("secret", appSecret)
	raw, ok := getJSON(ctx, authClient, "/cgi-bin/token", params)
	if !ok {
		return "", apperr.New("WECHAT_ACCESS_TOKEN_UNAVAILABLE", "微信接口调用暂时不可用，请稍后重试").WithStatus(503)
	}
	payload, err := asObject(raw)
	if err != nil {
		return "", err
	}
	token, _ := payload["access_token"].(string)
	if pyTruthy(payload["errcode"]) || token == "" {
		return "", apperr.New("WECHAT_ACCESS_TOKEN_FAILED", "微信接口凭证获取失败").
			WithStatus(502).
			WithDetails(apperr.D{"wechat_errcode": payload["errcode"]})
	}
	var expiresIn int64 = 7200
	if v, present := payload["expires_in"]; present {
		if expiresIn, err = pyInt(v); err != nil {
			return "", err
		}
	}
	ttl := expiresIn - 300
	if ttl < 60 {
		ttl = 60
	}
	if redisx.Ready() {
		_ = redisx.Default.Set(ctx, wechatTokenKey(appID), token, time.Duration(ttl)*time.Second)
	}
	return token, nil
}

// unlimitedCodeRequest 是 getwxacodeunlimit 的请求体（字段顺序与 Python dict 一致）。
type unlimitedCodeRequest struct {
	Scene      string `json:"scene"`
	Page       string `json:"page"`
	CheckPath  bool   `json:"check_path"`
	EnvVersion string `json:"env_version"`
	Width      int    `json:"width"`
}

func cachedMaterialCode(ctx context.Context, key codeKey) ([]byte, bool) {
	if !redisx.Ready() {
		return nil, false
	}
	code, ok, err := redisx.Default.Get(ctx, wechatCodeKey(key))
	if err != nil || !ok {
		return nil, false
	}
	return []byte(code), true
}

// waitCachedMaterialCode 在其它实例正在生成时短暂轮询缓存。
func waitCachedMaterialCode(ctx context.Context, key codeKey, timeout time.Duration) ([]byte, bool) {
	deadline := time.Now().Add(timeout)
	for {
		if code, ok := cachedMaterialCode(ctx, key); ok {
			return code, true
		}
		if time.Now().After(deadline) {
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// GenerateUnlimitedMaterialCode 对应 generate_unlimited_material_code(material_uuid, env, app_id)：
// 生成扫码出库页的不限量小程序码（scene 为去掉连字符的 UUID），按 (UUID, 环境, AppID) 在 Redis 缓存 7 天。
// materialUUID 为规范化的带连字符 UUID；env 为 trial / release。
func GenerateUnlimitedMaterialCode(ctx context.Context, materialUUID, env, appID string) ([]byte, error) {
	scene := strings.ReplaceAll(strings.ToLower(materialUUID), "-", "")
	return generateCachedUnlimitedCode(ctx, materialUUID, scene, "pages/outbound/outbound", env, appID)
}

// GenerateShareCode 生成分享查看页的小程序码：scene 为分享 token 去掉连字符的紧凑 UUID，
// page 固定为 pages/share/share，按 (分享 token, 环境, AppID) 在 Redis 缓存 7 天。
func GenerateShareCode(ctx context.Context, token, env, appID string) ([]byte, error) {
	scene := strings.ReplaceAll(strings.ToLower(token), "-", "")
	if scene == "" {
		return nil, apperr.New("VALIDATION_ERROR", "分享令牌无效").WithStatus(422)
	}
	return generateCachedUnlimitedCode(ctx, "share:"+token, scene, "pages/share/share", env, appID)
}

// generateCachedUnlimitedCode 是不限量小程序码的公共缓存流程：同一 cacheID / 环境 / AppID 复用 Redis 缓存，
// 并发请求用锁串行化，避免重复调用微信接口。
func generateCachedUnlimitedCode(ctx context.Context, cacheID, scene, page, env, appID string) ([]byte, error) {
	key := codeKey{uuid: cacheID, env: env, appID: appID}
	if code, ok := cachedMaterialCode(ctx, key); ok {
		return code, nil
	}
	if redisx.Ready() {
		lock, ok, lockErr := redisx.Default.TryLock(ctx, wechatCodeLockKey(key), 30*time.Second)
		if lockErr == nil && ok {
			defer func() { _ = lock.Release(context.WithoutCancel(ctx)) }()
			if code, ok := cachedMaterialCode(ctx, key); ok {
				return code, nil
			}
			return generateAndCacheUnlimitedCode(ctx, key, scene, page)
		}
		if code, ok := waitCachedMaterialCode(ctx, key, 5*time.Second); ok {
			return code, nil
		}
	}
	return generateAndCacheUnlimitedCode(ctx, key, scene, page)
}

func generateAndCacheUnlimitedCode(ctx context.Context, key codeKey, scene, page string) ([]byte, error) {
	code, err := generateUnlimitedCode(ctx, scene, page, key.env, key.appID)
	if err != nil {
		return nil, err
	}
	if redisx.Ready() {
		_ = redisx.Default.Set(ctx, wechatCodeKey(key), string(code), materialCodeTTL)
	}
	return code, nil
}

// GenerateLoginCode 生成扫码登录页的小程序码：scene 为会话 UUID 的紧凑形式，
// page 固定为 pages/web-login/web-login。登录码一次性且短命，不做缓存。
func GenerateLoginCode(ctx context.Context, sessionID, env, appID string) ([]byte, error) {
	scene := strings.ReplaceAll(strings.ToLower(sessionID), "-", "")
	if scene == "" {
		return nil, apperr.New("QR_SESSION_EXPIRED", "登录二维码已过期，请刷新后重新扫码").WithStatus(400)
	}
	return generateUnlimitedCode(ctx, scene, "pages/web-login/web-login", env, appID)
}

// loginSchemeRequest 是 generatescheme 的请求体：跳转 pages/web-login/web-login 并带 scene 查询参数，
// 1 天后失效（会话本身只有 5 分钟）。
type loginSchemeRequest struct {
	JumpWxa        loginSchemeJumpWxa `json:"jump_wxa"`
	IsExpire       bool               `json:"is_expire"`
	ExpireType     int                `json:"expire_type"`
	ExpireInterval int                `json:"expire_interval"`
}

type loginSchemeJumpWxa struct {
	Path       string `json:"path"`
	Query      string `json:"query"`
	EnvVersion string `json:"env_version"`
}

// GenerateLoginScheme 生成移动端网页登录用的小程序 URL Scheme（weixin://dl/business/?t=…）：
// 点击后直接打开小程序 pages/web-login/web-login?scene=<紧凑 UUID> 授权页。
// 与登录小程序码共用会话 scene 与小程序环境配置，登录会话短命，scheme 由调用方按会话缓存。
func GenerateLoginScheme(ctx context.Context, sessionID, env, appID string) (string, error) {
	scene := strings.ReplaceAll(strings.ToLower(sessionID), "-", "")
	if scene == "" {
		return "", apperr.New("QR_SESSION_EXPIRED", "登录二维码已过期，请刷新后重新扫码").WithStatus(400)
	}
	accessToken, err := getWechatAccessToken(ctx, appID)
	if err != nil {
		return "", err
	}
	unavailable := apperr.New("WECHAT_MINI_PROGRAM_SCHEME_UNAVAILABLE", "小程序授权链接生成服务暂时不可用，请稍后重试").WithStatus(503)
	payload, err := json.Marshal(loginSchemeRequest{
		JumpWxa: loginSchemeJumpWxa{
			Path:       "/pages/web-login/web-login",
			Query:      "scene=" + scene,
			EnvVersion: env,
		},
		IsExpire:       true,
		ExpireType:     1,
		ExpireInterval: 1,
	})
	if err != nil {
		return "", err
	}
	params := url.Values{}
	params.Set("access_token", accessToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wechatAPIBase()+"/wxa/generatescheme?"+params.Encode(), bytes.NewReader(payload))
	if err != nil {
		return "", unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := codeClient.Do(req)
	if err != nil {
		return "", unavailable
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", unavailable
	}
	raw, err := decodeJSON(body)
	if err != nil {
		return "", apperr.New("WECHAT_MINI_PROGRAM_SCHEME_INVALID_RESPONSE", "小程序授权链接生成服务返回异常").WithStatus(502)
	}
	obj, err := asObject(raw)
	if err != nil {
		return "", apperr.New("WECHAT_MINI_PROGRAM_SCHEME_INVALID_RESPONSE", "小程序授权链接生成服务返回异常").WithStatus(502)
	}
	if pyTruthy(obj["errcode"]) {
		return "", apperr.New("WECHAT_MINI_PROGRAM_SCHEME_FAILED", "小程序授权链接生成失败").
			WithStatus(502).
			WithDetails(apperr.D{"wechat_errcode": obj["errcode"]})
	}
	openlink, _ := obj["openlink"].(string)
	if openlink == "" {
		return "", apperr.New("WECHAT_MINI_PROGRAM_SCHEME_INVALID_RESPONSE", "小程序授权链接生成服务返回异常").WithStatus(502)
	}
	return openlink, nil
}

// generateUnlimitedCode 是不限量小程序码的公共实现（登录码与物资码共用）。
func generateUnlimitedCode(ctx context.Context, scene, page, env, appID string) ([]byte, error) {
	accessToken, err := getWechatAccessToken(ctx, appID)
	if err != nil {
		return nil, err
	}
	unavailable := apperr.New("WECHAT_MINI_PROGRAM_CODE_UNAVAILABLE", "小程序码生成服务暂时不可用，请稍后重试").WithStatus(503)
	payload, err := json.Marshal(unlimitedCodeRequest{
		Scene:      scene,
		Page:       page,
		CheckPath:  false,
		EnvVersion: env,
		Width:      430,
	})
	if err != nil {
		return nil, err
	}
	params := url.Values{}
	params.Set("access_token", accessToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wechatAPIBase()+"/wxa/getwxacodeunlimit?"+params.Encode(), bytes.NewReader(payload))
	if err != nil {
		return nil, unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := codeClient.Do(req)
	if err != nil {
		return nil, unavailable
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, unavailable
	}
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "image/") {
		return body, nil
	}
	raw, err := decodeJSON(body)
	if err != nil {
		return nil, apperr.New("WECHAT_MINI_PROGRAM_CODE_INVALID_RESPONSE", "小程序码生成服务返回异常").WithStatus(502)
	}
	obj, err := asObject(raw)
	if err != nil {
		return nil, err
	}
	return nil, apperr.New("WECHAT_MINI_PROGRAM_CODE_FAILED", "小程序码生成失败").
		WithStatus(502).
		WithDetails(apperr.D{"wechat_errcode": obj["errcode"]})
}
