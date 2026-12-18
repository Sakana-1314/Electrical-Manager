package agent

import (
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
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
	row := &model.AgentPromptTemplate{
		Content:   "查一下 {{ material_name }} 最近 {{days}} 天的计划",
		Arguments: []byte(`[{"name":"material_name","description":"物资","required":true},{"name":"days","description":"天数","required":false}]`),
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

func TestCapabilityPermissionAndURI(t *testing.T) {
	caller := Caller{Permissions: domain.PermPurchaseRead}
	if !CapabilityAllowed(caller, "") || !CapabilityAllowed(caller, "purchase:read") {
		t.Fatal("empty and held permissions should be allowed")
	}
	if CapabilityAllowed(caller, "purchase:write") {
		t.Fatal("missing permission should be denied")
	}
	if ResourceURI("guide") != "electrical://agent-resources/guide" {
		t.Fatal("unexpected resource URI")
	}
	if ResourceNameFromURI("electrical://agent-resources/guide") != "guide" {
		t.Fatal("resource URI should parse")
	}
	if ResourceNameFromURI("https://example.com/guide") != "" {
		t.Fatal("foreign URI should be rejected")
	}
}
