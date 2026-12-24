package mcp

// 校验 dev-architecture.md 的「MCP 服务」小节与代码一致：
//  1. 注册表里的每个工具都在文档里出现；
//  2. 文档明确说明工具直连 service（不再转发网页接口）；
//  3. MCP 链接只携带 token，不带 project 参数（文档与 web/src/config/env.ts 的 resolveMcpUrl）；
//  4. MCP JSON 配置把令牌放在 X-API-Token 请求头（文档与 env.ts 的 resolveMcpJson）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
)

const (
	mcpSectionStart = "#### MCP 服务（"
	mcpSectionEnd   = "#### 健康检查与接口文档"
)

func repoFile(t *testing.T, rel string) string {
	t.Helper()
	dir, _ := filepath.Abs(".")
	for {
		candidate := filepath.Join(dir, rel)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Skipf("%s not found", rel)
		}
		dir = parent
	}
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(repoFile(t, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func architectureDoc(t *testing.T) string {
	return readRepoFile(t, "docs/websites/pages/dev-architecture.md")
}

func mcpSection(t *testing.T) string {
	t.Helper()
	_, after, ok := strings.Cut(architectureDoc(t), mcpSectionStart)
	if !ok {
		t.Fatal("dev-architecture.md 缺少 MCP 小节标题")
	}
	section, _, ok := strings.Cut(after, mcpSectionEnd)
	if !ok {
		t.Fatal("dev-architecture.md 的 MCP 小节缺少结束标题")
	}
	return section
}

func TestDocumentedMCPToolsMatchCode(t *testing.T) {
	section := mcpSection(t)
	tools := agent.ListTools()
	if len(tools) == 0 {
		t.Fatal("MCP 服务没有注册任何工具")
	}
	for _, tool := range tools {
		if !strings.Contains(section, "`"+tool.Name+"`") {
			t.Errorf("dev-architecture.md 的 MCP 小节没有列出工具：%s", tool.Name)
		}
	}
	for _, keyword := range []string{"工具能力", "service"} {
		if !strings.Contains(section, keyword) {
			t.Errorf("dev-architecture.md 的 MCP 小节缺少「%s」说明", keyword)
		}
	}
	if strings.Contains(section, "`call_api_operation`") {
		t.Error("dev-architecture.md 的 MCP 小节仍描述已移除的 call_api_operation")
	}
}

func TestDocumentedMCPLinkHasNoProjectParameter(t *testing.T) {
	text := architectureDoc(t)
	if strings.Contains(text, "mcp/?project_id=") {
		t.Fatal("dev-architecture.md 里仍有带 project_id 的 MCP 链接写法")
	}
	var row string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| `resolveMcpUrl(") {
			row = line
		}
	}
	if row == "" {
		t.Fatal("dev-architecture.md 缺少 resolveMcpUrl 行")
	}
	if !strings.Contains(row, "token") {
		t.Fatal("resolveMcpUrl 行没有说明 token 参数")
	}
	if strings.Contains(row, "project_id") {
		t.Fatal("resolveMcpUrl 行不应再说明 project_id 参数")
	}
	_, body, ok := strings.Cut(readRepoFile(t, "web/src/config/env.ts"), "export function resolveMcpUrl")
	if !ok {
		t.Fatal("web/src/config/env.ts 缺少 resolveMcpUrl")
	}
	funcBody, _, _ := strings.Cut(body, "\n}\n")
	if !strings.Contains(funcBody, "token") {
		t.Fatal("env.ts 的 resolveMcpUrl 必须携带 token 参数")
	}
	if strings.Contains(funcBody, "project_id") || strings.Contains(funcBody, "projectId") {
		t.Fatal("env.ts 的 resolveMcpUrl 不应再带 project 参数")
	}
}

func TestDocumentedMCPJsonConfigUsesHeaderToken(t *testing.T) {
	text := architectureDoc(t)
	var row string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "| `resolveMcpJson(") {
			row = line
		}
	}
	if row == "" {
		t.Fatal("dev-architecture.md 缺少 resolveMcpJson 行")
	}
	if !strings.Contains(row, "X-API-Token") {
		t.Fatal("resolveMcpJson 行没有说明请求头令牌")
	}
	_, body, ok := strings.Cut(readRepoFile(t, "web/src/config/env.ts"), "export function resolveMcpJson")
	if !ok {
		t.Fatal("web/src/config/env.ts 缺少 resolveMcpJson")
	}
	funcBody, _, _ := strings.Cut(body, "\n}\n")
	for _, keyword := range []string{"mcpServers", "X-API-Token", "token"} {
		if !strings.Contains(funcBody, keyword) {
			t.Fatalf("env.ts 的 resolveMcpJson 缺少 %s", keyword)
		}
	}
	if strings.Contains(funcBody, "project_id") || strings.Contains(funcBody, "projectId") {
		t.Fatal("env.ts 的 resolveMcpJson 不应带 project 参数")
	}
}
