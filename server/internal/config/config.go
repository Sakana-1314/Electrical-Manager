// Package config 读取 APP_ 前缀的环境变量（兼容原 pydantic-settings 的变量名与 server/.env 文件）。
package config

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// WebhookConfig 是一个机器人渠道的环境变量配置（飞书 / 钉钉）。
type WebhookConfig struct {
	Enabled bool
	URL     string
	Secret  string
	Events  []string
}

// TurnstileConfig 是账号密码登录的人机验证配置（Cloudflare Turnstile）。
// Secret 只保存在后端环境变量；Hostnames 是 siteverify 返回的 hostname 白名单。
type TurnstileConfig struct {
	Enabled   bool
	Secret    string
	Hostnames []string
}

// AgentLLMConfig 是内置智能体使用的 OpenAI 兼容模型接口配置（仅环境变量）。
type AgentLLMConfig struct {
	Enabled bool
	BaseURL string
	APIKey  string
	Model   string
}

// Configured 表示模型接口已完整配置。
func (c AgentLLMConfig) Configured() bool {
	return c.Enabled && c.BaseURL != "" && c.APIKey != "" && c.Model != ""
}

type Settings struct {
	AppName     string
	Environment string
	DatabaseURL string
	// Redis 是必需依赖：会话、限流、幂等与读缓存都放在这里，启动时 PING 失败即退出。
	RedisURL                   string
	RedisKeyPrefix             string
	JWTSecret                  string
	JWTAlgorithm               string
	AccessTokenMinutes         int
	RefreshTokenDays           int
	LoginMaxAttempts           int // 同一客户端 IP 连续登录失败上限，达到后锁定 LoginLockMinutes 分钟
	LoginLockMinutes           int
	FernetKey                  string
	WechatMiniProgramAppID     string
	WechatMiniProgramAppSecret string
	// 小程序码环境（trial / release），不在管理端配置。
	WechatMiniProgramCodeEnv string
	// 飞书 / 钉钉机器人推送：地址、密钥、订阅事件都由环境变量提供。
	FeishuWebhook   WebhookConfig
	DingTalkWebhook WebhookConfig
	// 账号密码登录的人机验证（Cloudflare Turnstile）；未开启时登录不要求人机令牌。
	Turnstile TurnstileConfig
	// 内置智能体模型接口（仅环境变量）。
	AgentLLM AgentLLMConfig
	// 微信 ClawBot（iLink Bot API）绑定与消息中继：地址与协议版本可用环境变量覆盖，
	// 协议版本用于 channel_version / iLink-App-ClientVersion，腾讯提升最低版本时免发版调整。
	AgentWeChatBotBaseURL       string
	AgentWeChatBotClientVersion string
	// 微信接口根地址（默认官方地址；测试可指向本地桩服务）。
	WechatAPIBase      string
	UploadDir          string
	PreviewCacheDir    string // 缩略图缓存目录，独立于 UploadDir，便于单独清理
	PreviewConcurrency int    // 同时渲染缩略图的上限，超出的请求排队等待
	TemplateDir        string
	LogDir             string
	LogBackupCount     int
	MaxImageBytes      int64
	// WebBaseURL 是网页端站点地址（小程序「进入网页版」拼 web-view 地址用）；
	// 缺省时回落到 CORS 允许来源的第一条，再回落到请求 Host。
	WebBaseURL               string
	CORSOrigins              []string
	CORSAllowCredentials     bool
	CORSMaxAge               int
	AttachmentCleanupEnabled bool
	BuildTime                *string
	GitSHA                   *string
	Host                     string
	Port                     int
}

// S 是进程级配置单例，启动时由 Load 填充。
var S = &Settings{}

// BaseDir 是服务端根目录（默认取可执行文件所在目录的工作目录），用于拼默认数据路径。
func BaseDir() string {
	if dir := os.Getenv("APP_BASE_DIR"); dir != "" {
		return dir
	}
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func Load() (*Settings, error) {
	base := BaseDir()
	loadDotEnv(filepath.Join(base, ".env"))
	s := &Settings{
		AppName:                    env("APP_APP_NAME", "电气无忧"),
		Environment:                strings.ToLower(strings.TrimSpace(env("APP_ENVIRONMENT", "development"))),
		DatabaseURL:                env("APP_DATABASE_URL", "postgresql+asyncpg://spare:spare@postgresql:5432/spare_parts"),
		RedisURL:                   strings.TrimSpace(env("APP_REDIS_URL", "redis://127.0.0.1:6379/0")),
		RedisKeyPrefix:             env("APP_REDIS_KEY_PREFIX", "em:"),
		JWTSecret:                  env("APP_JWT_SECRET", "change-me-in-production"),
		JWTAlgorithm:               env("APP_JWT_ALGORITHM", "HS256"),
		FernetKey:                  env("APP_FERNET_KEY", ""),
		WechatMiniProgramAppID:     env("APP_WECHAT_MINI_PROGRAM_APP_ID", ""),
		WechatMiniProgramAppSecret: env("APP_WECHAT_MINI_PROGRAM_APP_SECRET", ""),
		WechatMiniProgramCodeEnv:   env("APP_WECHAT_MINI_PROGRAM_CODE_ENV", "release"),
		FeishuWebhook: WebhookConfig{
			URL:    strings.TrimSpace(env("APP_FEISHU_WEBHOOK_URL", "")),
			Secret: strings.TrimSpace(env("APP_FEISHU_WEBHOOK_SECRET", "")),
			Events: splitList(env("APP_FEISHU_WEBHOOK_EVENTS", "")),
		},
		DingTalkWebhook: WebhookConfig{
			URL:    strings.TrimSpace(env("APP_DINGTALK_WEBHOOK_URL", "")),
			Secret: strings.TrimSpace(env("APP_DINGTALK_WEBHOOK_SECRET", "")),
			Events: splitList(env("APP_DINGTALK_WEBHOOK_EVENTS", "")),
		},
		AgentLLM: AgentLLMConfig{
			BaseURL: strings.TrimRight(strings.TrimSpace(env("APP_AGENT_LLM_BASE_URL", "")), "/"),
			APIKey:  strings.TrimSpace(env("APP_AGENT_LLM_API_KEY", "")),
			Model:   strings.TrimSpace(env("APP_AGENT_LLM_MODEL", "")),
		},
		AgentWeChatBotBaseURL:       strings.TrimRight(strings.TrimSpace(env("APP_AGENT_WECHAT_BOT_BASE_URL", "https://ilinkai.weixin.qq.com")), "/"),
		AgentWeChatBotClientVersion: strings.TrimSpace(env("APP_AGENT_WECHAT_BOT_CLIENT_VERSION", "3.0.0")),
		WechatAPIBase:               strings.TrimRight(env("APP_WECHAT_API_BASE", "https://api.weixin.qq.com"), "/"),
		UploadDir:                   env("APP_UPLOAD_DIR", filepath.Join(base, "data", "uploads")),
		PreviewCacheDir:             env("APP_PREVIEW_CACHE_DIR", filepath.Join(base, "data", "preview-cache")),
		TemplateDir:                 env("APP_TEMPLATE_DIR", filepath.Join(base, "templates")),
		LogDir:                      env("APP_LOG_DIR", filepath.Join(base, "data", "logs")),
		Host:                        env("APP_HOST", "0.0.0.0"),
	}
	if s.WechatMiniProgramCodeEnv != "trial" && s.WechatMiniProgramCodeEnv != "release" {
		return nil, fmt.Errorf("APP_WECHAT_MINI_PROGRAM_CODE_ENV 只能是 trial 或 release")
	}
	var err error
	if s.FeishuWebhook.Enabled, err = envBool("APP_FEISHU_WEBHOOK_ENABLED", false); err != nil {
		return nil, err
	}
	if s.DingTalkWebhook.Enabled, err = envBool("APP_DINGTALK_WEBHOOK_ENABLED", false); err != nil {
		return nil, err
	}
	if s.FeishuWebhook.Enabled && s.FeishuWebhook.URL == "" {
		return nil, fmt.Errorf("启用 APP_FEISHU_WEBHOOK_ENABLED 时必须配置 APP_FEISHU_WEBHOOK_URL")
	}
	if s.DingTalkWebhook.Enabled && s.DingTalkWebhook.URL == "" {
		return nil, fmt.Errorf("启用 APP_DINGTALK_WEBHOOK_ENABLED 时必须配置 APP_DINGTALK_WEBHOOK_URL")
	}
	if s.AgentLLM.Enabled, err = envBool("APP_AGENT_LLM_ENABLED", false); err != nil {
		return nil, err
	}
	if s.AgentLLM.Enabled {
		if s.AgentLLM.BaseURL == "" {
			return nil, fmt.Errorf("启用 APP_AGENT_LLM_ENABLED 时必须配置 APP_AGENT_LLM_BASE_URL")
		}
		if s.AgentLLM.APIKey == "" {
			return nil, fmt.Errorf("启用 APP_AGENT_LLM_ENABLED 时必须配置 APP_AGENT_LLM_API_KEY")
		}
		if s.AgentLLM.Model == "" {
			return nil, fmt.Errorf("启用 APP_AGENT_LLM_ENABLED 时必须配置 APP_AGENT_LLM_MODEL")
		}
	}
	if s.Turnstile.Enabled, err = envBool("APP_TURNSTILE_ENABLED", false); err != nil {
		return nil, err
	}
	if s.Turnstile.Enabled {
		s.Turnstile.Secret = strings.TrimSpace(env("APP_TURNSTILE_SECRET", ""))
		s.Turnstile.Hostnames = splitList(env("APP_TURNSTILE_HOSTNAMES", ""))
		if s.Turnstile.Secret == "" {
			return nil, fmt.Errorf("启用 APP_TURNSTILE_ENABLED 时必须配置 APP_TURNSTILE_SECRET")
		}
		if len(s.Turnstile.Hostnames) == 0 {
			return nil, fmt.Errorf("启用 APP_TURNSTILE_ENABLED 时必须配置 APP_TURNSTILE_HOSTNAMES")
		}
	}
	if s.AgentWeChatBotBaseURL == "" {
		return nil, fmt.Errorf("APP_AGENT_WECHAT_BOT_BASE_URL 不能为空")
	}
	if !strings.HasPrefix(s.AgentWeChatBotBaseURL, "http://") && !strings.HasPrefix(s.AgentWeChatBotBaseURL, "https://") {
		return nil, fmt.Errorf("APP_AGENT_WECHAT_BOT_BASE_URL 必须是 http(s) 地址")
	}
	if err := validateClientVersion(s.AgentWeChatBotClientVersion); err != nil {
		return nil, err
	}
	if s.AccessTokenMinutes, err = envInt("APP_ACCESS_TOKEN_MINUTES", 30, 1); err != nil {
		return nil, err
	}
	if s.RefreshTokenDays, err = envInt("APP_REFRESH_TOKEN_DAYS", 7, 1); err != nil {
		return nil, err
	}
	if s.LoginMaxAttempts, err = envInt("APP_LOGIN_MAX_ATTEMPTS", 20, 1); err != nil {
		return nil, err
	}
	if s.LoginLockMinutes, err = envInt("APP_LOGIN_LOCK_MINUTES", 15, 1); err != nil {
		return nil, err
	}
	if s.LogBackupCount, err = envInt("APP_LOG_BACKUP_COUNT", 90, 1); err != nil {
		return nil, err
	}
	if s.CORSMaxAge, err = envInt("APP_CORS_MAX_AGE", 86400, 0); err != nil {
		return nil, err
	}
	if s.Port, err = envInt("APP_PORT", 8000, 1); err != nil {
		return nil, err
	}
	if strings.TrimSpace(s.RedisURL) == "" {
		return nil, fmt.Errorf("APP_REDIS_URL 不能为空")
	}
	maxImage, err := envInt("APP_MAX_IMAGE_BYTES", 10*1024*1024, 1)
	if err != nil {
		return nil, err
	}
	s.MaxImageBytes = int64(maxImage)
	if s.PreviewConcurrency, err = envInt("APP_PREVIEW_CONCURRENCY", 6, 1); err != nil {
		return nil, err
	}
	if s.CORSAllowCredentials, err = envBool("APP_CORS_ALLOW_CREDENTIALS", true); err != nil {
		return nil, err
	}
	if s.AttachmentCleanupEnabled, err = envBool("APP_ATTACHMENT_CLEANUP_ENABLED", true); err != nil {
		return nil, err
	}
	s.WebBaseURL = strings.TrimRight(strings.TrimSpace(env("APP_WEB_BASE_URL", "")), "/")
	for _, item := range strings.Split(env("APP_CORS_ORIGINS", ""), ",") {
		if item = strings.TrimSpace(item); item != "" {
			s.CORSOrigins = append(s.CORSOrigins, item)
		}
	}
	if v, ok := lookup("APP_BUILD_TIME"); ok && v != "" {
		s.BuildTime = &v
	}
	if v, ok := lookup("APP_GIT_SHA"); ok && v != "" {
		s.GitSHA = &v
	}
	if len([]rune(s.JWTSecret)) < 16 {
		return nil, fmt.Errorf("APP_JWT_SECRET 至少 16 个字符")
	}
	*S = *s
	return S, nil
}

// PostgresDSN 把 SQLAlchemy 风格的 `postgresql+asyncpg://user:pass@host:5432/db` 转换为 pgx 可用的
// `postgres://user:pass@host:5432/db`（去掉驱动后缀，会话时区固定为 UTC，与存 naive UTC 的口径一致）。
func (s *Settings) PostgresDSN() (string, error) {
	raw := strings.TrimSpace(s.DatabaseURL)
	scheme, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return "", fmt.Errorf("APP_DATABASE_URL 无法解析")
	}
	base := strings.SplitN(scheme, "+", 2)[0]
	if base != "postgresql" && base != "postgres" {
		return "", fmt.Errorf("APP_DATABASE_URL 必须是 PostgreSQL 连接串（postgresql://...）")
	}
	u, err := url.Parse("postgres://" + rest)
	if err != nil {
		return "", fmt.Errorf("APP_DATABASE_URL 无法解析: %w", err)
	}
	q := u.Query()
	if q.Get("timezone") == "" && q.Get("TimeZone") == "" {
		q.Set("timezone", "UTC")
	}
	// asyncpg 风格的 ssl 参数映射到 libpq 的 sslmode。
	if v := q.Get("ssl"); v != "" && q.Get("sslmode") == "" {
		q.Set("sslmode", v)
		q.Del("ssl")
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func lookup(key string) (string, bool) { return os.LookupEnv(key) }

// splitList 英文逗号分隔列表（去空白、去空项）。
func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func envInt(key string, fallback, minimum int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("%s 必须是整数", key)
	}
	if n < minimum {
		return 0, fmt.Errorf("%s 不能小于 %d", key, minimum)
	}
	return n, nil
}

func envBool(key string, fallback bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback, nil
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "y", "t":
		return true, nil
	case "0", "false", "no", "off", "n", "f":
		return false, nil
	}
	return false, fmt.Errorf("%s 必须是布尔值", key)
}

// validateClientVersion 校验 iLink 客户端协议版本（形如 3.0.0，三段 0-255 的整数）。
func validateClientVersion(raw string) error {
	parts := strings.Split(strings.TrimSpace(raw), ".")
	if len(parts) < 3 {
		return fmt.Errorf("APP_AGENT_WECHAT_BOT_CLIENT_VERSION 必须是 x.y.z 形式")
	}
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 || n > 255 {
			return fmt.Errorf("APP_AGENT_WECHAT_BOT_CLIENT_VERSION 的每段必须是 0-255 的整数")
		}
	}
	return nil
}

// loadDotEnv 读取 KEY=VALUE 行（不覆盖已存在的环境变量），与 pydantic-settings 的 env_file 行为一致。
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		i := strings.Index(line, "=")
		if i <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, val)
		}
	}
}
