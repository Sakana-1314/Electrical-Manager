package mcp

import (
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
)

func TestToolDefinitionsCoverRegistry(t *testing.T) {
	tools := agent.ListTools()
	if len(tools) == 0 {
		t.Fatal("no tools registered")
	}
	for _, tool := range tools {
		def := toolDefinition(tool)
		if def["name"] != tool.Name || def["title"] != tool.Title || def["description"] != tool.Description {
			t.Errorf("tool definition metadata mismatch for %s", tool.Name)
		}
		if def["inputSchema"] == nil {
			t.Errorf("tool %s missing inputSchema", tool.Name)
		}
		annotations, ok := def["annotations"].(map[string]any)
		if !ok || annotations["readOnlyHint"] != tool.ReadOnly || annotations["destructiveHint"] != tool.Destructive {
			t.Errorf("tool %s annotations mismatch", tool.Name)
		}
	}
}

func TestPurchaseToolAnnotations(t *testing.T) {
	read := toolDefinition(agent.ToolByName("search_purchase_plans"))
	if read["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Fatal("search_purchase_plans should be read-only")
	}
	write := toolDefinition(agent.ToolByName("create_purchase_plan"))
	if write["annotations"].(map[string]any)["readOnlyHint"] != false {
		t.Fatal("create_purchase_plan should not be read-only")
	}
	if _, ok := read["outputSchema"]; !ok {
		t.Fatal("tool definition should include outputSchema")
	}
}

func TestIdentityCallerMapsProjectAndPermissions(t *testing.T) {
	pid := int64(7)
	id := &identity{ID: 3, Username: "u", DisplayName: "用户", Perms: 8, ProjectID: &pid}
	caller := id.caller()
	if caller.UserID != 3 || caller.ProjectID != 7 || !caller.HasPermission(8) {
		t.Fatalf("unexpected caller: %+v", caller)
	}
}
