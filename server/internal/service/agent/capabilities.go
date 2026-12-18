package agent

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	ResourceURIPrefix = "electrical://agent-resources/"

	maxCapabilityNameRunes = 64
	maxCapabilityDescRunes = 1000
	maxResourceContent     = 200000
	maxPromptContent       = 50000
	maxPromptArguments     = 20
)

var (
	capabilityNameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
	argumentNameRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	placeholderRe    = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_]{0,31})\s*\}\}`)
)

// PromptArgument 是提示词模板的一个参数定义。
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// ResourceInput 是新建资源的字段。
type ResourceInput struct {
	Name        string
	Title       string
	Description string
	Content     string
	MimeType    string
	Permission  string
	Enabled     bool
}

// ResourcePatch 是修改资源的字段；空指针表示保持原值。
type ResourcePatch struct {
	Title       *string
	Description *string
	Content     *string
	MimeType    *string
	Permission  *string
	Enabled     *bool
	Version     int64
}

// PromptTemplateInput 是新建提示词模板的字段。
type PromptTemplateInput struct {
	Name        string
	Title       string
	Description string
	Content     string
	Arguments   []PromptArgument
	Permission  string
	Enabled     bool
}

// PromptTemplatePatch 是修改提示词模板的字段；空指针表示保持原值。
type PromptTemplatePatch struct {
	Title       *string
	Description *string
	Content     *string
	Arguments   *[]PromptArgument
	Permission  *string
	Enabled     *bool
	Version     int64
}

// ResourceURI 返回资源名称对应的稳定 MCP URI。
func ResourceURI(name string) string { return ResourceURIPrefix + name }

// ResourceNameFromURI 解析 MCP 资源 URI；格式不合法时返回空字符串。
func ResourceNameFromURI(uri string) string {
	if !strings.HasPrefix(uri, ResourceURIPrefix) {
		return ""
	}
	name := strings.TrimPrefix(uri, ResourceURIPrefix)
	if !capabilityNameRe.MatchString(name) {
		return ""
	}
	return name
}

func capabilityValidation(format string, args ...any) error {
	return apperr.New("VALIDATION_ERROR", fmt.Sprintf(format, args...)).WithStatus(422)
}

func validatePermissionKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	if _, ok := domain.PermissionForKey(key); !ok {
		return capabilityValidation("未知权限键：%s", key)
	}
	return nil
}

// CapabilityAllowed 判断调用者是否拥有资源或提示词模板要求的权限。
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

func validateResourceFields(name, title, description, content, mimeType, permission string) error {
	if !capabilityNameRe.MatchString(name) {
		return capabilityValidation("名称须以小写字母开头，仅含小写字母、数字、下划线和连字符，最长 64 位")
	}
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		return capabilityValidation("标题不能为空且不超过 120 个字符")
	}
	if utf8.RuneCountInString(description) > maxCapabilityDescRunes {
		return capabilityValidation("说明不超过 1000 个字符")
	}
	if utf8.RuneCountInString(content) > maxResourceContent {
		return capabilityValidation("资源内容不超过 200000 个字符")
	}
	if mimeType != "text/markdown" && mimeType != "text/plain" {
		return capabilityValidation("内容类型仅支持 text/markdown 或 text/plain")
	}
	return validatePermissionKey(permission)
}

// ListResources 按名称列出全部资源。
func ListResources(s *db.Session) ([]model.AgentResource, error) {
	var rows []model.AgentResource
	err := s.Select(&rows, "SELECT "+model.ColsAgentResource+" FROM agent_resource ORDER BY name ASC")
	return rows, err
}

// VisibleResources 返回调用者可用且已启用的资源。
func VisibleResources(s *db.Session, caller Caller) ([]model.AgentResource, error) {
	rows, err := ListResources(s)
	if err != nil {
		return nil, err
	}
	out := make([]model.AgentResource, 0, len(rows))
	for _, row := range rows {
		if row.Enabled && CapabilityAllowed(caller, row.Permission) {
			out = append(out, row)
		}
	}
	return out, nil
}

// GetResource 按名称读取资源。
func GetResource(s *db.Session, name string) (*model.AgentResource, error) {
	var row model.AgentResource
	found, err := s.Find(&row, "SELECT "+model.ColsAgentResource+" FROM agent_resource WHERE name = ?", name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("资源")
	}
	return &row, nil
}

// GetResourceForCaller 读取调用者可用且已启用的资源；无权访问与不存在采用同一错误。
func GetResourceForCaller(s *db.Session, caller Caller, name string) (*model.AgentResource, error) {
	row, err := GetResource(s, name)
	if err != nil {
		return nil, err
	}
	if !row.Enabled || !CapabilityAllowed(caller, row.Permission) {
		return nil, apperr.NotFound("资源")
	}
	return row, nil
}

// CreateResource 新建资源。
func CreateResource(s *db.Session, in ResourceInput) (*model.AgentResource, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	if in.MimeType == "" {
		in.MimeType = "text/markdown"
	}
	in.Permission = strings.TrimSpace(in.Permission)
	if err := validateResourceFields(in.Name, in.Title, in.Description, in.Content, in.MimeType, in.Permission); err != nil {
		return nil, err
	}
	if _, err := GetResource(s, in.Name); err == nil {
		return nil, apperr.New("DATA_CONFLICT", "资源名称已存在").WithStatus(409)
	}
	now := common.UTCNow()
	row := &model.AgentResource{
		Name: in.Name, Title: in.Title, Description: in.Description, Content: in.Content,
		MimeType: in.MimeType, Permission: in.Permission, Enabled: in.Enabled, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_resource (name, title, description, content, mime_type, permission, enabled, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		row.Name, row.Title, row.Description, row.Content, row.MimeType, row.Permission, row.Enabled, row.Version, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	row.ID = id
	return row, nil
}

// UpdateResource 修改资源，使用版本号乐观锁。
func UpdateResource(s *db.Session, name string, patch ResourcePatch) (*model.AgentResource, error) {
	var row model.AgentResource
	found, err := s.Find(&row, "SELECT "+model.ColsAgentResource+" FROM agent_resource WHERE name = ? FOR UPDATE", name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("资源")
	}
	if err := apperr.ValidateVersion(&patch.Version, row.Version); err != nil {
		return nil, err
	}
	if patch.Title != nil {
		row.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Description != nil {
		row.Description = *patch.Description
	}
	if patch.Content != nil {
		row.Content = *patch.Content
	}
	if patch.MimeType != nil {
		row.MimeType = *patch.MimeType
	}
	if patch.Permission != nil {
		row.Permission = strings.TrimSpace(*patch.Permission)
	}
	if patch.Enabled != nil {
		row.Enabled = *patch.Enabled
	}
	if err := validateResourceFields(row.Name, row.Title, row.Description, row.Content, row.MimeType, row.Permission); err != nil {
		return nil, err
	}
	row.Version++
	row.UpdatedAt = common.UTCNow()
	_, err = s.Exec("UPDATE agent_resource SET title = ?, description = ?, content = ?, mime_type = ?, permission = ?, enabled = ?, version = ?, updated_at = ? WHERE id = ?",
		row.Title, row.Description, row.Content, row.MimeType, row.Permission, row.Enabled, row.Version, row.UpdatedAt, row.ID)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// DeleteResource 删除资源，并使用版本号避免误删并发修改后的内容。
func DeleteResource(s *db.Session, name string, version int64) error {
	row, err := GetResource(s, name)
	if err != nil {
		return err
	}
	if err := apperr.ValidateVersion(&version, row.Version); err != nil {
		return err
	}
	_, err = s.Exec("DELETE FROM agent_resource WHERE id = ? AND version = ?", row.ID, version)
	return err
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

func promptArguments(raw jtype.JSON) []PromptArgument {
	out := []PromptArgument{}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		out = []PromptArgument{}
	}
	return out
}

func validatePromptFields(name, title, description, content, permission string, args []PromptArgument) error {
	if !capabilityNameRe.MatchString(name) {
		return capabilityValidation("名称须以小写字母开头，仅含小写字母、数字、下划线和连字符，最长 64 位")
	}
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 120 {
		return capabilityValidation("标题不能为空且不超过 120 个字符")
	}
	if utf8.RuneCountInString(description) > maxCapabilityDescRunes {
		return capabilityValidation("说明不超过 1000 个字符")
	}
	if strings.TrimSpace(content) == "" || utf8.RuneCountInString(content) > maxPromptContent {
		return capabilityValidation("模板正文不能为空且不超过 50000 个字符")
	}
	if err := validatePermissionKey(permission); err != nil {
		return err
	}
	return validatePromptArguments(args, content)
}

func encodePromptArguments(args []PromptArgument) (jtype.JSON, error) {
	if args == nil {
		args = []PromptArgument{}
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	return jtype.JSON(raw), nil
}

// ListPromptTemplates 按名称列出全部提示词模板。
func ListPromptTemplates(s *db.Session) ([]model.AgentPromptTemplate, error) {
	var rows []model.AgentPromptTemplate
	err := s.Select(&rows, "SELECT "+model.ColsAgentPromptTemplate+" FROM agent_prompt_template ORDER BY name ASC")
	return rows, err
}

// VisiblePromptTemplates 返回调用者可用且已启用的提示词模板。
func VisiblePromptTemplates(s *db.Session, caller Caller) ([]model.AgentPromptTemplate, error) {
	rows, err := ListPromptTemplates(s)
	if err != nil {
		return nil, err
	}
	out := make([]model.AgentPromptTemplate, 0, len(rows))
	for _, row := range rows {
		if row.Enabled && CapabilityAllowed(caller, row.Permission) {
			out = append(out, row)
		}
	}
	return out, nil
}

// GetPromptTemplate 按名称读取提示词模板。
func GetPromptTemplate(s *db.Session, name string) (*model.AgentPromptTemplate, error) {
	var row model.AgentPromptTemplate
	found, err := s.Find(&row, "SELECT "+model.ColsAgentPromptTemplate+" FROM agent_prompt_template WHERE name = ?", name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("提示词模板")
	}
	return &row, nil
}

// GetPromptTemplateForCaller 读取调用者可用且已启用的模板；adminCanReadDisabled 用于管理端预览。
func GetPromptTemplateForCaller(s *db.Session, caller Caller, name string, adminCanReadDisabled bool) (*model.AgentPromptTemplate, error) {
	row, err := GetPromptTemplate(s, name)
	if err != nil {
		return nil, err
	}
	if !CapabilityAllowed(caller, row.Permission) || (!row.Enabled && !(adminCanReadDisabled && caller.IsSystemAdmin())) {
		return nil, apperr.NotFound("提示词模板")
	}
	return row, nil
}

// CreatePromptTemplate 新建提示词模板。
func CreatePromptTemplate(s *db.Session, in PromptTemplateInput) (*model.AgentPromptTemplate, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	in.Permission = strings.TrimSpace(in.Permission)
	if in.Arguments == nil {
		in.Arguments = []PromptArgument{}
	}
	if err := validatePromptFields(in.Name, in.Title, in.Description, in.Content, in.Permission, in.Arguments); err != nil {
		return nil, err
	}
	if _, err := GetPromptTemplate(s, in.Name); err == nil {
		return nil, apperr.New("DATA_CONFLICT", "提示词模板名称已存在").WithStatus(409)
	}
	args, err := encodePromptArguments(in.Arguments)
	if err != nil {
		return nil, err
	}
	now := common.UTCNow()
	row := &model.AgentPromptTemplate{
		Name: in.Name, Title: in.Title, Description: in.Description, Content: in.Content,
		Arguments: args, Permission: in.Permission, Enabled: in.Enabled, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	id, err := s.Insert("INSERT INTO agent_prompt_template (name, title, description, content, arguments, permission, enabled, version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		row.Name, row.Title, row.Description, row.Content, row.Arguments, row.Permission, row.Enabled, row.Version, row.CreatedAt, row.UpdatedAt)
	if err != nil {
		return nil, err
	}
	row.ID = id
	return row, nil
}

// UpdatePromptTemplate 修改提示词模板，使用版本号乐观锁。
func UpdatePromptTemplate(s *db.Session, name string, patch PromptTemplatePatch) (*model.AgentPromptTemplate, error) {
	var row model.AgentPromptTemplate
	found, err := s.Find(&row, "SELECT "+model.ColsAgentPromptTemplate+" FROM agent_prompt_template WHERE name = ? FOR UPDATE", name)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.NotFound("提示词模板")
	}
	if err := apperr.ValidateVersion(&patch.Version, row.Version); err != nil {
		return nil, err
	}
	if patch.Title != nil {
		row.Title = strings.TrimSpace(*patch.Title)
	}
	if patch.Description != nil {
		row.Description = *patch.Description
	}
	if patch.Content != nil {
		row.Content = *patch.Content
	}
	if patch.Arguments != nil {
		args, err := encodePromptArguments(*patch.Arguments)
		if err != nil {
			return nil, err
		}
		row.Arguments = args
	}
	if patch.Permission != nil {
		row.Permission = strings.TrimSpace(*patch.Permission)
	}
	if patch.Enabled != nil {
		row.Enabled = *patch.Enabled
	}
	args := promptArguments(row.Arguments)
	if err := validatePromptFields(row.Name, row.Title, row.Description, row.Content, row.Permission, args); err != nil {
		return nil, err
	}
	row.Version++
	row.UpdatedAt = common.UTCNow()
	_, err = s.Exec("UPDATE agent_prompt_template SET title = ?, description = ?, content = ?, arguments = ?, permission = ?, enabled = ?, version = ?, updated_at = ? WHERE id = ?",
		row.Title, row.Description, row.Content, row.Arguments, row.Permission, row.Enabled, row.Version, row.UpdatedAt, row.ID)
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// DeletePromptTemplate 删除提示词模板，并使用版本号避免误删并发修改后的内容。
func DeletePromptTemplate(s *db.Session, name string, version int64) error {
	row, err := GetPromptTemplate(s, name)
	if err != nil {
		return err
	}
	if err := apperr.ValidateVersion(&version, row.Version); err != nil {
		return err
	}
	_, err = s.Exec("DELETE FROM agent_prompt_template WHERE id = ? AND version = ?", row.ID, version)
	return err
}

// PromptTemplateArguments 返回模板的参数定义。
func PromptTemplateArguments(row *model.AgentPromptTemplate) []PromptArgument {
	return promptArguments(row.Arguments)
}

// RenderPromptTemplate 按参数渲染模板；只做文本替换，不执行表达式。
func RenderPromptTemplate(row *model.AgentPromptTemplate, values map[string]string) (string, error) {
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
