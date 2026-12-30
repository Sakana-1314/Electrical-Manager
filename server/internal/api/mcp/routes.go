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

const instructions = "先用 purchase_get_workbench 了解当前用户、当前申购项目、待办数量与建议动作；台账相关任务先调用 ledger_get_workbench 了解全局台账与标签概况。" +
	"工具不返回数据库内部 id，每条申购计划 / 记录 / 台账都带限时签名引用 ref：后续查看详情、修改或转入时把 ref 原样传回（不要修改或编造；有效期约 30 分钟，过期返回 REF_EXPIRED，被改动或跨类型 / 跨项目返回 REF_INVALID，重新查询即可获取新 ref）。" +
	"查询申购计划用 purchase_search_plans（bucket 表示业务阶段：uncoded 待编码、ready_to_transfer 可转记录、deferred 暂不申购、archived 已归档；query 搜名称/型号/编码等）；" +
	"查询结果带 ref、version、workflow_stage、blocking_reasons、available_actions 与 suggested_next。" +
	"用 purchase_get_plan / purchase_get_record 传 ref 查看详情，也支持 query 模糊查找；匹配多条时返回 AMBIGUOUS 与带 ref 的候选。" +
	"台账标签用完整路径（如“配电柜 / 低压柜 / 抽屉柜”），查询标签用 ledger_search_tags，查询台账用 ledger_search_items，查看详情用 ledger_get_item。" +
	"修改台账只能用 ledger_update_item 的 fields 传要改的字段、clear_fields 显式清空可空字段、add_tags / remove_tags 增删标签；未传入的字段保持原值，不要回传完整对象或整表覆盖标签；图片用 ledger_add_item_image / ledger_remove_item_image / ledger_reorder_item_images，并传 image_ref。" +
	"修改前使用最新 version；转入申购记录前可先用 dry_run=true 预检并传 refs。优先直接采用 suggested_next 里给出的参数。" +
	"工具返回的错误是 JSON（code / message / details / suggested_next），按建议修正参数后再重试，不要编造 ref、version 或结果。" +
	"当前申购项目固定使用默认项目（MCP 链接只携带 token，不传 project 参数）；台账是全局数据、不依赖项目；写操作只在用户明确要求时执行。" +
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
	pid, source, err := resolveProject(s)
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

// resolveProject MCP 请求固定使用默认项目（链接不携带 project_id，传了也忽略）。
func resolveProject(s *db.Session) (*int64, *string, error) {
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
				"title":       "电气无忧",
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
