// Package mcp 实现面向外部 AI Agent 的 MCP 服务（Streamable HTTP，无状态，JSON 响应）。
//
// 工具来自 internal/service/agent 的专用能力注册表：直接调用业务 service，不再依赖或转发网页接口。
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const maxRequestBodyBytes = 16 * 1024 * 1024

const instructions = "先用 purchase_get_workbench 了解当前用户、当前申购项目、待办数量与建议动作。" +
	"查询申购计划用 purchase_search_plans（bucket 表示业务阶段：uncoded 待编码、ready_to_transfer 可转记录、deferred 暂不申购、archived 已归档；query 搜名称/型号/编码等）；" +
	"查询结果带 id、version、workflow_stage、blocking_reasons、available_actions 与 suggested_next。" +
	"按 id 查看详情用 purchase_get_plan / purchase_get_record，按名称或单号查找时如果返回 AMBIGUOUS 请从候选中选择 id。" +
	"修改前使用最新 version；转入申购记录前可先用 dry_run=true 预检。" +
	"工具返回的错误是 JSON（code / message / details / suggested_next），按建议修正参数后再重试，不要编造 id、version 或结果。" +
	"当前申购项目由 MCP 连接决定（链接 ?project_id= 优先，缺省时用默认项目）；写操作只在用户明确要求时执行。" +
	"知识资源可通过 resources/list 与 resources/read 读取；可复用的提问模板通过 prompts/list 与 prompts/get 获取。"

// Register 挂载 /api/v1/mcp/。
func Register(r *web.Router) {
	r.Raw().Any("/mcp/", serve)
}

// identity 是一次 MCP 请求的令牌身份与项目上下文。
type identity struct {
	ID            int64
	Username      string
	DisplayName   string
	Perms         domain.Permission
	ProjectID     *int64
	ProjectSource *string
}

func (i *identity) caller() agent.Caller {
	var pid int64
	if i.ProjectID != nil {
		pid = *i.ProjectID
	}
	var src string
	if i.ProjectSource != nil {
		src = *i.ProjectSource
	}
	return agent.Caller{
		UserID:        i.ID,
		Username:      i.Username,
		DisplayName:   i.DisplayName,
		Permissions:   i.Perms,
		ProjectID:     pid,
		ProjectSource: src,
	}
}

func sendAuthError(c *gin.Context, message string) {
	body := fmt.Sprintf(`{"code":"INVALID_TOKEN","message":"%s"}`, message)
	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("Content-Length", strconv.Itoa(len(body)))
	c.Status(401)
	_, _ = c.Writer.WriteString(body)
	c.Abort()
}

func authenticate(c *gin.Context) (*identity, bool) {
	query := c.Request.URL.Query()
	token := query.Get("token")
	if token == "" {
		token = c.GetHeader("X-API-Token")
		authz := c.GetHeader("Authorization")
		scheme, credential, _ := strings.Cut(authz, " ")
		if token == "" && strings.EqualFold(scheme, "bearer") && credential != "" {
			token = credential
		}
	}
	if token == "" {
		sendAuthError(c, "缺少 MCP 接口令牌")
		return nil, false
	}
	s := db.NewSession(c.Request.Context())
	defer s.Close()
	user, err := auth.FindUserByAPIToken(s, token)
	if err != nil {
		web.WriteError(c, err)
		return nil, false
	}
	pid, source, err := resolveProject(s, query.Get("project_id"))
	if err != nil {
		web.WriteError(c, err)
		return nil, false
	}
	if user == nil {
		sendAuthError(c, "MCP 接口令牌无效")
		return nil, false
	}
	return &identity{
		ID: user.ID, Username: user.Username, DisplayName: user.DisplayName,
		Perms: domain.Permission(user.Permissions).Normalize(), ProjectID: pid, ProjectSource: source,
	}, true
}

// resolveProject MCP 请求的项目：链接 ?project_id= → 默认项目。
// 合法但已停用 / 不存在的 id 不回退到它，而是继续按下一档解析。
func resolveProject(s *db.Session, link string) (*int64, *string, error) {
	if raw := strings.TrimSpace(link); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err == nil && id > 0 {
			p, err := auth.GetProject(s, id)
			if err != nil {
				return nil, nil, err
			}
			if p != nil && p.Enabled {
				src := "link"
				return &p.ID, &src, nil
			}
		}
	}
	p, err := auth.DefaultProject(s)
	if err != nil || p == nil {
		return nil, nil, err
	}
	src := "default"
	return &p.ID, &src, nil
}

// ---------------- JSON-RPC / Streamable HTTP ----------------

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

var supportedVersions = []string{"2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

func writeJSON(c *gin.Context, status int, v any) {
	body, _ := json.Marshal(v)
	c.Header("Content-Type", "application/json")
	c.Header("Content-Length", strconv.Itoa(len(body)))
	c.Status(status)
	_, _ = c.Writer.Write(body)
}

func serve(c *gin.Context) {
	ident, ok := authenticate(c)
	if !ok {
		return
	}
	if c.Request.Method != http.MethodPost {
		// 无状态模式不提供 GET SSE 流与 DELETE 会话终止。
		c.Header("Allow", "POST")
		writeJSON(c, http.StatusMethodNotAllowed, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32000, Message: "Method Not Allowed"}})
		return
	}
	ct := c.GetHeader("Content-Type")
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "application/json") {
		writeJSON(c, http.StatusUnsupportedMediaType, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32000, Message: "Unsupported Media Type: Content-Type must be application/json"}})
		return
	}
	accept := strings.ToLower(c.GetHeader("Accept"))
	if accept != "" && !strings.Contains(accept, "application/json") && !strings.Contains(accept, "*/*") {
		writeJSON(c, http.StatusNotAcceptable, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32000, Message: "Not Acceptable: Client must accept application/json"}})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxRequestBodyBytes+1))
	if err != nil || len(body) > maxRequestBodyBytes {
		writeJSON(c, http.StatusRequestEntityTooLarge, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32600, Message: "Request body too large"}})
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			writeJSON(c, 400, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "Parse error"}})
			return
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp := dispatch(c, ident, req); resp != nil {
				out = append(out, *resp)
			}
		}
		if len(out) == 0 {
			c.Status(http.StatusAccepted)
			return
		}
		writeJSON(c, 200, out)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil || req.Method == "" {
		writeJSON(c, 400, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "Parse error: Invalid JSON-RPC message"}})
		return
	}
	resp := dispatch(c, ident, req)
	if resp == nil {
		c.Status(http.StatusAccepted)
		return
	}
	writeJSON(c, 200, resp)
}

func dispatch(c *gin.Context, ident *identity, req rpcRequest) *rpcResponse {
	isNotification := len(req.ID) == 0 || string(req.ID) == "null"
	if isNotification {
		return nil
	}
	resp := &rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		version := supportedVersions[len(supportedVersions)-1]
		for _, v := range supportedVersions {
			if v == params.ProtocolVersion {
				version = v
			}
		}
		resp.Result = map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"experimental": map[string]any{},
				"tools":        map[string]any{"listChanged": false},
				"resources":    map[string]any{"subscribe": false, "listChanged": false},
				"prompts":      map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":        "spare-parts-management",
				"title":       "备件管理系统",
				"description": "通过受控工具能力查询与操作备件、库存、申购等业务数据。",
				"version":     "2.0.0",
			},
			"instructions": instructions,
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		tools, err := agent.ListVisibleTools(c.Request.Context(), ident.caller())
		if err != nil {
			resp.Error = &rpcError{Code: -32603, Message: "Internal error: " + err.Error()}
			return resp
		}
		out := make([]map[string]any, len(tools))
		for i, t := range tools {
			out[i] = toolDefinition(t)
		}
		resp.Result = map[string]any{"tools": out}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "Invalid params"}
			return resp
		}
		resp.Result = callTool(c, ident, params.Name, params.Arguments)
	case "resources/list":
		result, err := listResources(c, ident)
		if err != nil {
			resp.Error = &rpcError{Code: -32603, Message: "Internal error: " + err.Error()}
			return resp
		}
		resp.Result = result
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "Invalid params"}
			return resp
		}
		result, rpcErr, err := readResource(c, ident, params.URI)
		if err != nil {
			resp.Error = &rpcError{Code: -32603, Message: "Internal error: " + err.Error()}
		} else if rpcErr != nil {
			resp.Error = rpcErr
		} else {
			resp.Result = result
		}
	case "prompts/list":
		result, err := listPrompts(c, ident)
		if err != nil {
			resp.Error = &rpcError{Code: -32603, Message: "Internal error: " + err.Error()}
			return resp
		}
		resp.Result = result
	case "prompts/get":
		var params struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			resp.Error = &rpcError{Code: -32602, Message: "Invalid params"}
			return resp
		}
		result, rpcErr, err := getPrompt(c, ident, params.Name, params.Arguments)
		if err != nil {
			resp.Error = &rpcError{Code: -32603, Message: "Internal error: " + err.Error()}
		} else if rpcErr != nil {
			resp.Error = rpcErr
		} else {
			resp.Result = result
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "Method not found"}
	}
	return resp
}

func listResources(c *gin.Context, ident *identity) (map[string]any, error) {
	s := db.NewSession(c.Request.Context())
	defer s.Close()
	rows, err := agent.VisibleResources(s, ident.caller())
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = map[string]any{
			"uri": agent.ResourceURI(row.Name), "name": row.Name, "title": row.Title,
			"description": row.Description, "mimeType": row.MimeType,
		}
	}
	return map[string]any{"resources": out}, nil
}

func readResource(c *gin.Context, ident *identity, uri string) (map[string]any, *rpcError, error) {
	name := agent.ResourceNameFromURI(uri)
	if name == "" {
		return nil, &rpcError{Code: -32602, Message: "Invalid params: uri is not a valid resource URI"}, nil
	}
	s := db.NewSession(c.Request.Context())
	defer s.Close()
	row, err := agent.GetResourceForCaller(s, ident.caller(), name)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
			return nil, &rpcError{Code: -32002, Message: "Resource not found"}, nil
		}
		return nil, nil, err
	}
	return map[string]any{
		"contents": []any{map[string]any{"uri": uri, "mimeType": row.MimeType, "text": row.Content}},
	}, nil, nil
}

func listPrompts(c *gin.Context, ident *identity) (map[string]any, error) {
	s := db.NewSession(c.Request.Context())
	defer s.Close()
	rows, err := agent.VisiblePromptTemplates(s, ident.caller())
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(rows))
	for i := range rows {
		row := &rows[i]
		args := make([]map[string]any, 0)
		for _, arg := range agent.PromptTemplateArguments(row) {
			args = append(args, map[string]any{
				"name": arg.Name, "description": arg.Description, "required": arg.Required,
			})
		}
		out[i] = map[string]any{
			"name": row.Name, "title": row.Title, "description": row.Description, "arguments": args,
		}
	}
	return map[string]any{"prompts": out}, nil
}

func getPrompt(c *gin.Context, ident *identity, name string, args map[string]string) (map[string]any, *rpcError, error) {
	s := db.NewSession(c.Request.Context())
	defer s.Close()
	row, err := agent.GetPromptTemplateForCaller(s, ident.caller(), name, false)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "NOT_FOUND" {
			return nil, &rpcError{Code: -32602, Message: "Prompt not found"}, nil
		}
		return nil, nil, err
	}
	if args == nil {
		args = map[string]string{}
	}
	content, err := agent.RenderPromptTemplate(row, args)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == "VALIDATION_ERROR" {
			return nil, &rpcError{Code: -32602, Message: "Invalid params: " + ae.Message}, nil
		}
		return nil, nil, err
	}
	result := map[string]any{
		"messages": []any{map[string]any{
			"role": "user", "content": map[string]any{"type": "text", "text": content},
		}},
	}
	if row.Description != "" {
		result["description"] = row.Description
	}
	return result, nil, nil
}

func toolDefinition(t *agent.Tool) map[string]any {
	annotations := map[string]any{
		"title":           t.Title,
		"readOnlyHint":    t.ReadOnly,
		"destructiveHint": t.Destructive,
		"idempotentHint":  t.Idempotent,
	}
	out := map[string]any{
		"name":        t.Name,
		"title":       t.Title,
		"description": t.Description,
		"inputSchema": t.InputSchema,
		"annotations": annotations,
	}
	if t.OutputSchema != nil {
		out["outputSchema"] = t.OutputSchema
	}
	return out
}

func callTool(c *gin.Context, ident *identity, name string, args json.RawMessage) map[string]any {
	result, err := agent.ExecuteTool(c.Request.Context(), ident.caller(), name, args)
	if err != nil {
		text, _ := json.Marshal(agent.ToolErrorPayload(err))
		return map[string]any{
			"content": []any{map[string]any{"type": "text", "text": string(text)}},
			"isError": true,
		}
	}
	text, _ := json.Marshal(result)
	structured, ok := result.(map[string]any)
	if !ok {
		structured = map[string]any{"result": result}
	}
	return map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": string(text)}},
		"structuredContent": structured,
		"isError":           false,
	}
}
