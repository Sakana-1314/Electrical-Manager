package agent

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
)

const (
	maxPromptContent   = 50000
	maxPromptArguments = 20
)

var (
	argumentNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	placeholderRe  = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]{0,31})\s*\}\}`)
)

// PromptArgument 是提示词模板的一个参数定义。
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// PromptTemplate 是代码侧写死的提示词模板定义；管理端只允许启停。
type PromptTemplate struct {
	Name        string
	Title       string
	Description string
	Content     string
	Arguments   []PromptArgument
	Permission  string
	Enabled     bool
	Version     int64
	UpdatedAt   time.Time
}

func builtinPromptTemplates() []*PromptTemplate {
	return []*PromptTemplate{
		{
			Name: "purchase_recent_plans", Title: "最近申购计划",
			Description: "查看最近的申购计划与当前阶段",
			Content:     "查一下最近的申购计划",
			Arguments:   []PromptArgument{},
			Permission:  "purchase:read",
		},
		{
			Name: "purchase_uncoded_materials", Title: "待编码物资",
			Description: "查看尚未维护物料编码的物资",
			Content:     "有哪些还没有物料编码的物资？",
			Arguments:   []PromptArgument{},
			Permission:  "purchase:read",
		},
		{
			Name: "purchase_recent_records", Title: "采购进度",
			Description: "查看最近申购记录及采购进度",
			Content:     "查看最近的申购记录采购进度",
			Arguments:   []PromptArgument{},
			Permission:  "purchase:read",
		},
	}
}

func capabilityValidation(format string, args ...any) error {
	return apperr.New("VALIDATION_ERROR", fmt.Sprintf(format, args...)).WithStatus(422)
}

// CapabilityAllowed 判断调用者是否拥有提示词模板要求的权限。
func CapabilityAllowed(caller Caller, permission string) bool {
	if strings.TrimSpace(permission) == "" {
		return true
	}
	perm, ok := domain.PermissionForKey(permission)
	if !ok {
		return false
	}
	return caller.HasPermission(perm)
}

func validatePromptArguments(args []PromptArgument, content string) error {
	if len(args) > maxPromptArguments {
		return capabilityValidation("参数不超过 20 个")
	}
	seen := make(map[string]bool, len(args))
	for i := range args {
		args[i].Name = strings.TrimSpace(args[i].Name)
		args[i].Description = strings.TrimSpace(args[i].Description)
		if !argumentNameRe.MatchString(args[i].Name) {
			return capabilityValidation("参数名须以小写字母开头，仅含小写字母、数字和下划线，最长 32 位")
		}
		if seen[args[i].Name] {
			return capabilityValidation("参数名重复：%s", args[i].Name)
		}
		if utf8.RuneCountInString(args[i].Description) > 200 {
			return capabilityValidation("参数说明不超过 200 个字符")
		}
		seen[args[i].Name] = true
	}
	for _, m := range placeholderRe.FindAllStringSubmatch(content, -1) {
		if !seen[m[1]] {
			return capabilityValidation("模板使用了未声明的参数：%s", m[1])
		}
	}
	rest := placeholderRe.ReplaceAllString(content, "")
	if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return capabilityValidation("占位符格式应为 {{参数名}}")
	}
	return nil
}

func validatePromptTemplateFields(content, permission string, args []PromptArgument) error {
	if strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > maxPromptContent {
		return capabilityValidation("模板正文不能为空且不超过 50000 个字符")
	}
	if permission != "" {
		if _, ok := domain.PermissionForKey(permission); !ok {
			return capabilityValidation("未知权限键：%s", permission)
		}
	}
	return validatePromptArguments(args, content)
}

func promptTemplateFromSettings(base *PromptTemplate, settings *appsettings.DisabledListSettings) *PromptTemplate {
	row := *base
	row.Enabled = !settings.DisabledSet()[base.Name]
	row.Version = settings.Version
	row.UpdatedAt = time.Unix(0, 0).UTC()
	if settings.UpdatedAt != nil {
		row.UpdatedAt = settings.UpdatedAt.Time
	}
	return &row
}

// ListPromptTemplates 按代码侧固定顺序列出全部提示词模板，并用启停配置填充 Enabled / Version。
func ListPromptTemplates(s *db.Session) ([]PromptTemplate, error) {
	settings, err := appsettings.GetPromptTemplateSettingsCached(s.Ctx())
	if err != nil {
		return nil, err
	}
	rows := builtinPromptTemplates()
	out := make([]PromptTemplate, len(rows))
	for i, row := range rows {
		out[i] = *promptTemplateFromSettings(row, settings)
	}
	return out, nil
}

// VisiblePromptTemplates 返回调用者可用且已启用的提示词模板。
func VisiblePromptTemplates(s *db.Session, caller Caller) ([]PromptTemplate, error) {
	rows, err := ListPromptTemplates(s)
	if err != nil {
		return nil, err
	}
	out := make([]PromptTemplate, 0, len(rows))
	for i := range rows {
		if rows[i].Enabled && CapabilityAllowed(caller, rows[i].Permission) {
			out = append(out, rows[i])
		}
	}
	return out, nil
}

// GetPromptTemplate 按名称读取代码侧固定提示词模板。
func GetPromptTemplate(s *db.Session, name string) (*PromptTemplate, error) {
	settings, err := appsettings.GetPromptTemplateSettingsCached(s.Ctx())
	if err != nil {
		return nil, err
	}
	for _, row := range builtinPromptTemplates() {
		if row.Name == name {
			return promptTemplateFromSettings(row, settings), nil
		}
	}
	return nil, apperr.NotFound("提示词模板")
}

// GetPromptTemplateForCaller 读取调用者可用且已启用的模板；adminCanReadDisabled 用于管理端预览。
func GetPromptTemplateForCaller(s *db.Session, caller Caller, name string, adminCanReadDisabled bool) (*PromptTemplate, error) {
	row, err := GetPromptTemplate(s, name)
	if err != nil {
		return nil, err
	}
	if !CapabilityAllowed(caller, row.Permission) || (!row.Enabled && !(adminCanReadDisabled && caller.IsSystemAdmin())) {
		return nil, apperr.NotFound("提示词模板")
	}
	return row, nil
}

// UpdatePromptTemplateEnabled 启停一个代码侧固定提示词模板（乐观锁）。
func UpdatePromptTemplateEnabled(s *db.Session, name string, enabled bool, version int64) (*PromptTemplate, error) {
	base := (*PromptTemplate)(nil)
	for _, row := range builtinPromptTemplates() {
		if row.Name == name {
			base = row
			break
		}
	}
	if base == nil {
		return nil, apperr.NotFound("提示词模板")
	}
	current, err := appsettings.GetPromptTemplateSettings(s)
	if err != nil {
		return nil, err
	}
	disabled := make([]string, 0, len(current.Disabled)+1)
	for _, key := range current.Disabled {
		if key == name {
			continue
		}
		disabled = append(disabled, key)
	}
	if !enabled {
		disabled = append(disabled, name)
	}
	next, err := appsettings.UpdatePromptTemplateSettings(s, disabled, version)
	if err != nil {
		return nil, err
	}
	return promptTemplateFromSettings(base, next), nil
}

// PromptTemplateArguments 返回模板的参数定义。
func PromptTemplateArguments(row *PromptTemplate) []PromptArgument {
	if row == nil {
		return []PromptArgument{}
	}
	out := make([]PromptArgument, len(row.Arguments))
	copy(out, row.Arguments)
	return out
}

// RenderPromptTemplate 按参数渲染模板；只做文本替换，不执行表达式。
func RenderPromptTemplate(row *PromptTemplate, values map[string]string) (string, error) {
	args := PromptTemplateArguments(row)
	known := make(map[string]bool, len(args))
	for _, arg := range args {
		known[arg.Name] = true
	}
	for name := range values {
		if !known[name] {
			return "", capabilityValidation("模板没有参数：%s", name)
		}
	}
	for _, arg := range args {
		if arg.Required && strings.TrimSpace(values[arg.Name]) == "" {
			return "", capabilityValidation("缺少必填参数：%s", arg.Name)
		}
	}
	out := placeholderRe.ReplaceAllStringFunc(row.Content, func(match string) string {
		parts := placeholderRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		v := values[parts[1]]
		if strings.TrimSpace(v) == "" {
			return ""
		}
		return v
	})
	return out, nil
}

// RenderPromptForCaller 校验模板可用性并渲染。
func RenderPromptForCaller(s *db.Session, caller Caller, name string, values map[string]string) (string, error) {
	row, err := GetPromptTemplateForCaller(s, caller, name, true)
	if err != nil {
		return "", err
	}
	return RenderPromptTemplate(row, values)
}
