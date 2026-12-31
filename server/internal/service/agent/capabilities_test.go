package agent

import (
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
)

func TestValidatePromptArguments(t *testing.T) {
	args := []PromptArgument{{Name: "material_name", Description: "物资名称", Required: true}}
	if err := validatePromptArguments(args, "查一下 {{material_name}} 的申购计划"); err != nil {
		t.Fatalf("valid template rejected: %v", err)
	}
	if err := validatePromptArguments(args, "查一下 {{unknown}}"); err == nil {
		t.Fatal("undeclared placeholder should be rejected")
	}
	if err := validatePromptArguments(args, "查一下 {{material_name"); err == nil {
		t.Fatal("unclosed placeholder should be rejected")
	}
	duplicate := []PromptArgument{{Name: "a"}, {Name: "a"}}
	if err := validatePromptArguments(duplicate, "{{a}}"); err == nil {
		t.Fatal("duplicate argument should be rejected")
	}
}

func TestRenderPromptTemplate(t *testing.T) {
	row := &PromptTemplate{
		Content:   "查一下 {{ material_name }} 最近 {{days}} 天的计划",
		Arguments: []PromptArgument{{Name: "material_name", Description: "物资", Required: true}, {Name: "days", Description: "天数"}},
	}
	got, err := RenderPromptTemplate(row, map[string]string{"material_name": "交流接触器"})
	if err != nil {
		t.Fatal(err)
	}
	if got != "查一下 交流接触器 最近  天的计划" {
		t.Fatalf("render = %q", got)
	}
	if _, err := RenderPromptTemplate(row, map[string]string{}); err == nil {
		t.Fatal("missing required argument should fail")
	}
	if _, err := RenderPromptTemplate(row, map[string]string{"material_name": "x", "other": "y"}); err == nil {
		t.Fatal("unknown argument should fail")
	}
}

func TestCapabilityPermission(t *testing.T) {
	caller := Caller{Permissions: domain.PermPurchaseRead}
	if !CapabilityAllowed(caller, "") || !CapabilityAllowed(caller, "purchase:read") {
		t.Fatal("empty and held permissions should be allowed")
	}
	if CapabilityAllowed(caller, "purchase:write") {
		t.Fatal("missing permission should be denied")
	}
}

func TestBuiltinPromptTemplatesAreValid(t *testing.T) {
	templates := builtinPromptTemplates()
	if len(templates) == 0 {
		t.Fatal("expected builtin prompt templates")
	}
	seen := map[string]bool{}
	for _, tpl := range templates {
		if tpl.Name == "" || tpl.Title == "" || tpl.Content == "" {
			t.Errorf("template %q has empty fields", tpl.Name)
		}
		if seen[tpl.Name] {
			t.Errorf("duplicate template name %s", tpl.Name)
		}
		seen[tpl.Name] = true
		if err := validatePromptTemplateFields(tpl.Content, tpl.Permission, tpl.Arguments); err != nil {
			t.Errorf("template %s invalid: %v", tpl.Name, err)
		}
		if tpl.Permission != "" {
			if _, ok := domain.PermissionForKey(tpl.Permission); !ok {
				t.Errorf("template %s references unknown permission %q", tpl.Name, tpl.Permission)
			}
		}
	}
}

func TestBuiltinProfilesBindToolModules(t *testing.T) {
	profiles := builtinProfiles()
	if len(profiles) == 0 {
		t.Fatal("expected builtin profiles")
	}
	seenID, seenName := map[int64]bool{}, map[string]bool{}
	for _, p := range profiles {
		if p.ID <= 0 || p.Name == "" || p.SystemPrompt == "" {
			t.Errorf("profile %+v has empty fields", p)
		}
		if seenID[p.ID] {
			t.Errorf("duplicate profile id %d", p.ID)
		}
		if seenName[p.Name] {
			t.Errorf("duplicate profile name %s", p.Name)
		}
		seenID[p.ID], seenName[p.Name] = true, true
		if p.ToolsEnabled && len(p.ToolModules) == 0 {
			t.Errorf("profile %s enables tools without binding any module", p.Name)
		}
	}
	if !ProfileUsable(&AgentProfile{Name: "申购助手", SystemPrompt: "提示词", Enabled: true}) {
		t.Fatal("enabled agent with prompt should be usable")
	}
	if ProfileUsable(&AgentProfile{Name: "空提示词", SystemPrompt: "  ", Enabled: true}) {
		t.Fatal("agent without prompt must not be usable")
	}
	if ProfileUsable(&AgentProfile{Name: "停用", SystemPrompt: "提示词", Enabled: false}) {
		t.Fatal("disabled agent must not be usable")
	}
	if ProfileUsable(nil) {
		t.Fatal("nil profile must not be usable")
	}
}
