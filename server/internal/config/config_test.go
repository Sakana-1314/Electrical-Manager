package config

// 对应原 Python 的 tests/test_excel_export_service.py::test_default_template_directory_is_inside_backend_code
// 与 tests/test_init_sql.py::test_excel_templates_are_json_specs_not_binary_workbooks：
// 默认模板目录是服务端代码内的 templates/，且其中只有三份 JSON 模板规格（不提交二进制工作簿）。

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestDefaultTemplateDirectoryIsInsideServerCode(t *testing.T) {
	serverDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	prev := *S
	t.Cleanup(func() { *S = prev })
	t.Setenv("APP_BASE_DIR", serverDir)
	if v, ok := os.LookupEnv("APP_TEMPLATE_DIR"); ok {
		t.Cleanup(func() { os.Setenv("APP_TEMPLATE_DIR", v) })
		os.Unsetenv("APP_TEMPLATE_DIR")
	}
	if _, err := os.Stat(filepath.Join(serverDir, ".env")); err == nil {
		t.Skip("server/.env 存在，可能覆盖默认值")
	}
	t.Setenv("APP_JWT_SECRET", "test-secret-that-is-long-enough-123456")

	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(serverDir, "templates"); s.TemplateDir != want {
		t.Fatalf("TemplateDir = %s, want %s", s.TemplateDir, want)
	}
}

func TestExcelTemplatesAreJSONSpecsNotBinaryWorkbooks(t *testing.T) {
	entries, err := os.ReadDir("../../templates")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	want := []string{"material-code-application.json", "purchase-application.json", "purchase-approval.json"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("templates/ = %v, want %v", names, want)
	}
}

// preparePreviewEnv 在临时目录下准备配置环境，避免读到仓库里的 server/.env。
func preparePreviewEnv(t *testing.T) string {
	t.Helper()
	prev := *S
	t.Cleanup(func() { *S = prev })
	base := t.TempDir()
	t.Setenv("APP_BASE_DIR", base)
	t.Setenv("APP_JWT_SECRET", "test-secret-that-is-long-enough-123456")
	for _, key := range []string{"APP_PREVIEW_CACHE_DIR", "APP_PREVIEW_CONCURRENCY"} {
		if v, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { os.Setenv(key, v) })
			os.Unsetenv(key)
		}
	}
	return base
}

func TestPreviewSettingsDefaults(t *testing.T) {
	base := preparePreviewEnv(t)
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.PreviewConcurrency != 6 {
		t.Fatalf("PreviewConcurrency = %d, want 6", s.PreviewConcurrency)
	}
	want := filepath.Join(base, "data", "preview-cache")
	if s.PreviewCacheDir != want {
		t.Fatalf("PreviewCacheDir = %s, want %s", s.PreviewCacheDir, want)
	}
}

func TestPreviewSettingsFromEnv(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_PREVIEW_CONCURRENCY", "3")
	t.Setenv("APP_PREVIEW_CACHE_DIR", filepath.Join("tmp", "previews"))
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.PreviewConcurrency != 3 {
		t.Fatalf("PreviewConcurrency = %d, want 3", s.PreviewConcurrency)
	}
	if want := filepath.Join("tmp", "previews"); s.PreviewCacheDir != want {
		t.Fatalf("PreviewCacheDir = %s, want %s", s.PreviewCacheDir, want)
	}
}

func TestPreviewConcurrencyRejectsInvalid(t *testing.T) {
	for _, value := range []string{"0", "-1", "abc"} {
		preparePreviewEnv(t)
		t.Setenv("APP_PREVIEW_CONCURRENCY", value)
		if _, err := Load(); err == nil {
			t.Fatalf("APP_PREVIEW_CONCURRENCY=%q 应报错", value)
		}
	}
}

func TestEnvOnlyIntegrationSettings(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_WECHAT_MINI_PROGRAM_CODE_ENV", "trial")
	t.Setenv("APP_FEISHU_WEBHOOK_ENABLED", "true")
	t.Setenv("APP_FEISHU_WEBHOOK_URL", "https://open.feishu.cn/open-apis/bot/v2/hook/x")
	t.Setenv("APP_FEISHU_WEBHOOK_SECRET", "feishu-secret")
	t.Setenv("APP_FEISHU_WEBHOOK_EVENTS", "stock.outbound.created, mini_program.user.bound")

	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.WechatMiniProgramCodeEnv != "trial" {
		t.Fatalf("code env = %q", s.WechatMiniProgramCodeEnv)
	}
	if !s.FeishuWebhook.Enabled || s.FeishuWebhook.URL == "" || s.FeishuWebhook.Secret != "feishu-secret" {
		t.Fatalf("feishu webhook: %+v", s.FeishuWebhook)
	}
	if !reflect.DeepEqual(s.FeishuWebhook.Events, []string{"stock.outbound.created", "mini_program.user.bound"}) {
		t.Fatalf("feishu events = %v", s.FeishuWebhook.Events)
	}
}

func TestWebhookEnabledRequiresURL(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_DINGTALK_WEBHOOK_ENABLED", "true")
	t.Setenv("APP_DINGTALK_WEBHOOK_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("启用 Webhook 但缺少 URL 时应启动失败")
	}
}

func TestLoginRateLimitDefaults(t *testing.T) {
	preparePreviewEnv(t)
	// 清空外部环境可能残留的值，确保读到代码默认值。
	t.Setenv("APP_LOGIN_MAX_ATTEMPTS", "")
	t.Setenv("APP_LOGIN_LOCK_MINUTES", "")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.LoginMaxAttempts != 20 {
		t.Fatalf("LoginMaxAttempts = %d, want 20", s.LoginMaxAttempts)
	}
	if s.LoginLockMinutes != 15 {
		t.Fatalf("LoginLockMinutes = %d, want 15", s.LoginLockMinutes)
	}
}

func TestLoginRateLimitFromEnv(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_LOGIN_MAX_ATTEMPTS", "3")
	t.Setenv("APP_LOGIN_LOCK_MINUTES", "30")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.LoginMaxAttempts != 3 || s.LoginLockMinutes != 30 {
		t.Fatalf("LoginMaxAttempts/LoginLockMinutes = %d/%d, want 3/30", s.LoginMaxAttempts, s.LoginLockMinutes)
	}
}

func TestLoginRateLimitRejectsInvalid(t *testing.T) {
	for _, key := range []string{"APP_LOGIN_MAX_ATTEMPTS", "APP_LOGIN_LOCK_MINUTES"} {
		for _, value := range []string{"0", "-1", "abc"} {
			t.Run(key+"="+value, func(t *testing.T) {
				preparePreviewEnv(t)
				t.Setenv(key, value)
				if _, err := Load(); err == nil {
					t.Fatalf("%s=%q 应报错", key, value)
				}
			})
		}
	}
}

func TestEnvironmentIsTrimmedAndLowercased(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_ENVIRONMENT", "  Production ")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Environment != "production" {
		t.Fatalf("Environment = %q, want production", s.Environment)
	}
}

func TestAgentLLMEnvValidation(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_AGENT_LLM_ENABLED", "false")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.AgentLLM.Configured() {
		t.Fatal("disabled agent LLM should not be configured")
	}

	t.Setenv("APP_AGENT_LLM_ENABLED", "true")
	t.Setenv("APP_AGENT_LLM_BASE_URL", "https://example.com/v1")
	t.Setenv("APP_AGENT_LLM_API_KEY", "")
	t.Setenv("APP_AGENT_LLM_MODEL", "test-model")
	if _, err := Load(); err == nil {
		t.Fatal("enabled agent LLM without API key should fail startup")
	}

	t.Setenv("APP_AGENT_LLM_API_KEY", "secret")
	s, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !s.AgentLLM.Configured() || s.AgentLLM.Model != "test-model" {
		t.Fatalf("unexpected agent LLM config: %+v", s.AgentLLM)
	}
}

func TestAgentWeChatBotSettings(t *testing.T) {
	preparePreviewEnv(t)
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.AgentWeChatBotBaseURL != "https://ilinkai.weixin.qq.com" {
		t.Fatalf("AgentWeChatBotBaseURL = %q", s.AgentWeChatBotBaseURL)
	}
	if s.AgentWeChatBotClientVersion != "3.0.0" {
		t.Fatalf("AgentWeChatBotClientVersion = %q", s.AgentWeChatBotClientVersion)
	}

	t.Setenv("APP_AGENT_WECHAT_BOT_BASE_URL", " http://127.0.0.1:9000/ ")
	t.Setenv("APP_AGENT_WECHAT_BOT_CLIENT_VERSION", " 3.1.2 ")
	s, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.AgentWeChatBotBaseURL != "http://127.0.0.1:9000" {
		t.Fatalf("AgentWeChatBotBaseURL = %q", s.AgentWeChatBotBaseURL)
	}
	if s.AgentWeChatBotClientVersion != "3.1.2" {
		t.Fatalf("AgentWeChatBotClientVersion = %q", s.AgentWeChatBotClientVersion)
	}

	for _, version := range []string{"3.0", "3.0.0-beta", "3.0.256", "v3.0.0"} {
		preparePreviewEnv(t)
		t.Setenv("APP_AGENT_WECHAT_BOT_CLIENT_VERSION", version)
		if _, err := Load(); err == nil {
			t.Fatalf("APP_AGENT_WECHAT_BOT_CLIENT_VERSION=%q 应报错", version)
		}
	}

	preparePreviewEnv(t)
	t.Setenv("APP_AGENT_WECHAT_BOT_CLIENT_VERSION", "3.0.0")
	t.Setenv("APP_AGENT_WECHAT_BOT_BASE_URL", "ilinkai.weixin.qq.com")
	if _, err := Load(); err == nil {
		t.Fatal("非 http(s) 的 APP_AGENT_WECHAT_BOT_BASE_URL 应报错")
	}
}

func TestTurnstileSettings(t *testing.T) {
	preparePreviewEnv(t)
	t.Setenv("APP_TURNSTILE_ENABLED", "")
	t.Setenv("APP_TURNSTILE_SECRET", "")
	t.Setenv("APP_TURNSTILE_HOSTNAMES", "")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Turnstile.Enabled {
		t.Fatal("未配置时 Turnstile 应默认关闭")
	}

	t.Setenv("APP_TURNSTILE_ENABLED", "true")
	if _, err := Load(); err == nil {
		t.Fatal("启用 Turnstile 但缺少 Secret 应报错")
	}
	t.Setenv("APP_TURNSTILE_SECRET", " secret-key ")
	if _, err := Load(); err == nil {
		t.Fatal("启用 Turnstile 但缺少 Hostnames 应报错")
	}
	t.Setenv("APP_TURNSTILE_HOSTNAMES", " electrical.yangrucheng.top, spare.example.com ")
	s, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Turnstile.Enabled || s.Turnstile.Secret != "secret-key" {
		t.Fatalf("unexpected turnstile config: %+v", s.Turnstile)
	}
	if !reflect.DeepEqual(s.Turnstile.Hostnames, []string{"electrical.yangrucheng.top", "spare.example.com"}) {
		t.Fatalf("turnstile hostnames = %v", s.Turnstile.Hostnames)
	}
}
