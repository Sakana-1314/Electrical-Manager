package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const (
	wsProtocolVersion = 1
	wsAuthTimeout     = 5 * time.Second
	wsIdleTimeout     = 60 * time.Second
	wsWriteTimeout    = 10 * time.Second
	wsMaxMessageBytes = 64 << 10
	wsMaxContentRunes = 8000
	wsTurnCancelNone  = ""
)

const (
	wsCloseUnauthorized websocket.StatusCode = 4401
	wsCloseProtocol     websocket.StatusCode = 4400
	wsCloseGoingAway    websocket.StatusCode = 1001
)

// wsHub 记录当前进程内的智能体 WebSocket 连接，服务优雅退出时主动关闭以取消回合并落库中断状态。
type wsHub struct {
	mu    sync.Mutex
	conns map[*wsSession]struct{}
}

var activeWS = &wsHub{conns: make(map[*wsSession]struct{})}

func (h *wsHub) add(s *wsSession) {
	h.mu.Lock()
	h.conns[s] = struct{}{}
	h.mu.Unlock()
}

func (h *wsHub) remove(s *wsSession) {
	h.mu.Lock()
	delete(h.conns, s)
	h.mu.Unlock()
}

// CloseActiveWebSockets 关闭所有智能体 WebSocket 连接（服务退出时调用）。
func CloseActiveWebSockets() {
	activeWS.mu.Lock()
	conns := make([]*wsSession, 0, len(activeWS.conns))
	for s := range activeWS.conns {
		conns = append(conns, s)
	}
	activeWS.mu.Unlock()
	for _, s := range conns {
		s.closeWith(wsCloseGoingAway, "server shutting down")
	}
}

type wsInbound struct {
	Type           string `json:"type"`
	Token          string `json:"token"`
	TurnID         string `json:"turn_id"`
	ConversationID int64  `json:"conversation_id"`
	Content        string `json:"content"`
	TS             int64  `json:"ts"`
}

type wsOutbound struct {
	Type           string `json:"type"`
	Protocol       int    `json:"protocol,omitempty"`
	ProjectID      int64  `json:"project_id,omitempty"`
	TurnID         string `json:"turn_id,omitempty"`
	ConversationID int64  `json:"conversation_id,omitempty"`
	Event          string `json:"event,omitempty"`
	Data           any    `json:"data,omitempty"`
	Code           string `json:"code,omitempty"`
	Message        string `json:"message,omitempty"`
	Details        any    `json:"details,omitempty"`
	TS             int64  `json:"ts,omitempty"`
}

type wsSession struct {
	conn        *websocket.Conn
	projectID   int64
	caller      agent.Caller
	tokenExpiry time.Time

	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.Mutex
	writeMu   sync.Mutex
	active    *wsActiveTurn
	closeOnce sync.Once
	closed    bool
	turnWG    sync.WaitGroup
}

type wsActiveTurn struct {
	id     string
	cancel context.CancelFunc
}

func (s *wsSession) write(v any) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.closed {
		return errors.New("websocket closed")
	}
	ctx, cancel := context.WithTimeout(s.ctx, wsWriteTimeout)
	defer cancel()
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.conn.Write(ctx, websocket.MessageText, data)
}

func (s *wsSession) closeWith(code websocket.StatusCode, reason string) {
	s.closeOnce.Do(func() {
		s.writeMu.Lock()
		s.closed = true
		s.writeMu.Unlock()
		s.cancel()
		_ = s.conn.Close(code, reason)
	})
}

func (s *wsSession) sendErrorFrame(code, message string) {
	_ = s.write(wsOutbound{Type: "error", Code: code, Message: message})
}

func (s *wsSession) sendRejected(turnID string, err error) {
	code, message, details := wsErrorPayload(err)
	_ = s.write(wsOutbound{Type: "turn.rejected", TurnID: turnID, Code: code, Message: message, Details: details})
}

func wsErrorPayload(err error) (string, string, any) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code, ae.Message, ae.Details
	}
	var ve *web.ValidationError
	if errors.As(err, &ve) {
		return "VALIDATION_ERROR", "请求参数校验失败", map[string]any{"errors": ve.Errors}
	}
	slog.Error("agent websocket error", "error", err)
	return "INTERNAL_SERVER_ERROR", "服务内部异常，请联系管理员", nil
}

// registerWS 注册智能体 WebSocket 端点（鉴权在连接首帧完成，不使用 HTTP 依赖链）。
func registerWS(r *web.Router) {
	r.Raw().GET("/agent/ws", serveWS)
}

func serveWS(g *gin.Context) {
	if !wsOriginAllowed(g.Request) {
		web.WriteErrorBody(g, http.StatusForbidden, "FORBIDDEN", "来源不被允许", nil)
		return
	}
	conn, err := websocket.Accept(g.Writer, g.Request, &websocket.AcceptOptions{
		// 已在 wsOriginAllowed 中按项目 CORS 白名单校验 Origin；无 Origin 的小程序 / 原生客户端放行。
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	conn.SetReadLimit(wsMaxMessageBytes)

	ctx, cancel := context.WithCancel(g.Request.Context())
	s := &wsSession{
		conn:   conn,
		ctx:    ctx,
		cancel: cancel,
	}
	activeWS.add(s)
	defer func() {
		activeWS.remove(s)
		s.shutdown()
	}()

	authed, err := s.authenticate()
	if err != nil {
		code, message, _ := wsErrorPayload(err)
		s.sendErrorFrame(code, message)
		s.closeWith(wsCloseProtocol, "authentication failed")
		return
	}
	if !authed {
		return
	}
	if err := s.resolveProject(strings.TrimSpace(g.Query("project_id"))); err != nil {
		code, message, _ := wsErrorPayload(err)
		s.sendErrorFrame(code, message)
		s.closeWith(wsCloseProtocol, "project unavailable")
		return
	}
	if err := s.write(wsOutbound{Type: "ready", Protocol: wsProtocolVersion, ProjectID: s.projectID}); err != nil {
		return
	}
	s.readLoop()
}

func (s *wsSession) shutdown() {
	s.mu.Lock()
	active := s.active
	s.mu.Unlock()
	if active != nil && active.cancel != nil {
		active.cancel()
	}
	s.cancel()
	s.turnWG.Wait()
	s.writeMu.Lock()
	s.closed = true
	s.writeMu.Unlock()
	_ = s.conn.CloseNow()
}

func (s *wsSession) authenticate() (bool, error) {
	raw, err := s.readJSON(wsAuthTimeout)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && s.ctx.Err() == nil {
			return false, apperr.New("UNAUTHORIZED", "认证超时，请重新连接").WithStatus(401)
		}
		return false, err
	}
	if raw.Type != "auth" {
		return false, apperr.New("INVALID_MESSAGE", "首帧必须是 auth 认证消息").WithStatus(400)
	}
	sess := db.NewSession(s.ctx)
	defer sess.Close()
	u, expiresAt, err := auth.AuthenticateToken(sess, strings.TrimSpace(raw.Token))
	if err != nil {
		return false, err
	}
	s.caller = agent.Caller{
		UserID:      u.ID,
		ProjectID:   0,
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Permissions: domain.Permission(u.Permissions).Normalize(),
	}
	if !s.caller.HasPermission(domain.PermAIUse) {
		return false, apperr.New("PERMISSION_DENIED", "没有使用 AI 能力的权限").WithStatus(403)
	}
	s.tokenExpiry = expiresAt
	return true, nil
}

// resolveProject 解析智能体工具使用的申购项目上下文：项目参数可选，用于沿用申购模块当前选中的项目；
// 缺省、非法或已停用时回退默认项目，仍不可用则保持无项目上下文（仅需项目的工具会报 PROJECT_REQUIRED）。
func (s *wsSession) resolveProject(raw string) error {
	sess := db.NewSession(s.ctx)
	defer sess.Close()
	if raw != "" {
		if projectID, ok := web.ParseIntString(raw); ok && projectID > 0 {
			if p, err := auth.RequireProjectByID(sess, projectID); err == nil {
				s.projectID = p.ID
				s.caller.ProjectID = p.ID
				return nil
			}
		}
	}
	p, err := auth.DefaultProject(sess)
	if err != nil {
		return err
	}
	if p != nil {
		s.projectID = p.ID
		s.caller.ProjectID = p.ID
	}
	return nil
}

func (s *wsSession) tokenExpired() bool {
	return !s.tokenExpiry.IsZero() && !time.Now().Before(s.tokenExpiry)
}

func (s *wsSession) readJSON(timeout time.Duration) (wsInbound, error) {
	var msg wsInbound
	ctx, cancel := context.WithTimeout(s.ctx, timeout)
	defer cancel()
	typ, data, err := s.conn.Read(ctx)
	if err != nil {
		return msg, err
	}
	if typ != websocket.MessageText {
		return msg, apperr.New("INVALID_MESSAGE", "仅支持文本 JSON 帧").WithStatus(400)
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return msg, apperr.New("INVALID_MESSAGE", "消息不是有效的 JSON").WithStatus(400)
	}
	if msg.Type == "" {
		return msg, apperr.New("INVALID_MESSAGE", "消息缺少 type").WithStatus(400)
	}
	return msg, nil
}

func (s *wsSession) readLoop() {
	for {
		msg, err := s.readJSON(wsIdleTimeout)
		if err != nil {
			if s.ctx.Err() == nil {
				var ae *apperr.Error
				if errors.As(err, &ae) {
					s.sendErrorFrame(ae.Code, ae.Message)
					s.closeWith(wsCloseProtocol, ae.Code)
					return
				}
				if errors.Is(err, context.DeadlineExceeded) {
					idleErr := apperr.New("IDLE_TIMEOUT", "连接空闲超时，请重新连接")
					s.sendErrorFrame(idleErr.Code, idleErr.Message)
					s.closeWith(wsCloseProtocol, "idle timeout")
				}
			}
			return
		}
		// 令牌到期且当前没有进行中的回合：通知客户端刷新令牌并重连。
		if s.tokenExpired() && s.activeTurn() == nil {
			s.sendErrorFrame("INVALID_TOKEN", "登录凭证无效或已过期")
			s.closeWith(wsCloseUnauthorized, "token expired")
			return
		}
		switch msg.Type {
		case "ping":
			if err := s.write(wsOutbound{Type: "pong", TS: msg.TS}); err != nil {
				return
			}
		case "turn.start":
			s.handleTurnStart(msg)
		case "turn.cancel":
			s.cancelTurn(msg.TurnID)
		default:
			s.sendErrorFrame("INVALID_MESSAGE", "不支持的消息类型："+msg.Type)
			// 未知类型视为协议错误，关闭连接避免客户端持续发送无效帧。
			s.closeWith(wsCloseProtocol, "unknown message type")
			return
		}
	}
}

func (s *wsSession) activeTurn() *wsActiveTurn {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

func (s *wsSession) handleTurnStart(msg wsInbound) {
	turnID, err := validateWSTurnID(msg.TurnID)
	if err != nil {
		_, message, _ := wsErrorPayload(err)
		code, _ := wsErrorCode(err)
		_ = s.write(wsOutbound{Type: "turn.rejected", TurnID: strings.TrimSpace(msg.TurnID), Code: code, Message: message})
		return
	}
	content := strings.TrimSpace(msg.Content)
	if content == "" || utf8.RuneCountInString(content) > wsMaxContentRunes {
		_ = s.write(wsOutbound{
			Type: "turn.rejected", TurnID: turnID, Code: "VALIDATION_ERROR", Message: "请求参数校验失败",
			Details: map[string]any{"errors": []web.FieldError{{
				Type: "value_error", Loc: []any{"content"},
				Msg: "content 不能为空且不超过 8000 字", Input: msg.Content,
			}}},
		})
		return
	}
	if msg.ConversationID <= 0 {
		_ = s.write(wsOutbound{
			Type: "turn.rejected", TurnID: turnID, Code: "VALIDATION_ERROR", Message: "请求参数校验失败",
			Details: map[string]any{"errors": []web.FieldError{{
				Type: "value_error", Loc: []any{"conversation_id"}, Msg: "conversation_id 必须是正整数", Input: msg.ConversationID,
			}}},
		})
		return
	}
	if s.tokenExpired() {
		s.sendErrorFrame("INVALID_TOKEN", "登录凭证无效或已过期")
		s.closeWith(wsCloseUnauthorized, "token expired")
		return
	}

	s.mu.Lock()
	if s.active != nil {
		s.mu.Unlock()
		_ = s.write(wsOutbound{Type: "turn.rejected", TurnID: turnID, Code: "RESOURCE_BUSY", Message: "当前连接已有正在处理的对话，请稍候"})
		return
	}
	turnCtx, cancel := context.WithCancel(s.ctx)
	active := &wsActiveTurn{id: turnID, cancel: cancel}
	s.active = active
	s.turnWG.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.turnWG.Done()
		defer cancel()
		defer func() {
			s.mu.Lock()
			if s.active == active {
				s.active = nil
			}
			s.mu.Unlock()
		}()
		s.runTurn(turnCtx, turnID, msg.ConversationID, content)
	}()
}

func validateWSTurnID(raw string) (string, error) {
	key, err := web.ValidateIdempotencyKey(raw)
	if err != nil {
		// 复用幂等键错误码，但字段名为 turn_id，避免客户端误以为是 HTTP 请求头。
		var ae *apperr.Error
		if errors.As(err, &ae) {
			message := "turn_id 不能为空"
			if ae.Code == "IDEMPOTENCY_KEY_INVALID" {
				message = "turn_id 格式无效：仅支持 1-64 位可见 ASCII 字符"
			}
			return "", apperr.New(ae.Code, message).WithStatus(ae.Status)
		}
		return "", err
	}
	return key, nil
}

func wsErrorCode(err error) (string, bool) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Code, true
	}
	return "", false
}

func (s *wsSession) cancelTurn(turnID string) {
	id := strings.TrimSpace(turnID)
	s.mu.Lock()
	active := s.active
	if active != nil && (id == wsTurnCancelNone || id == active.id) {
		active.cancel()
	}
	s.mu.Unlock()
}

func (s *wsSession) clearActive(turnID string) {
	s.mu.Lock()
	if s.active != nil && (turnID == "" || s.active.id == turnID) {
		s.active = nil
	}
	s.mu.Unlock()
}

func (s *wsSession) runTurn(ctx context.Context, turnID string, conversationID int64, content string) {
	leaseCtx, release, err := agent.AcquireConversationLease(ctx, conversationID)
	if err != nil {
		s.sendRejected(turnID, err)
		return
	}
	var releaseOnce sync.Once
	releaseTurn := func() { releaseOnce.Do(release) }
	defer releaseTurn()
	prepared, err := agent.PrepareTurn(leaseCtx, s.caller, conversationID, turnID, content)
	if err != nil {
		s.sendRejected(turnID, err)
		return
	}
	if err := s.write(wsOutbound{Type: "turn.started", TurnID: turnID, ConversationID: conversationID}); err != nil {
		return
	}
	doneSent := false
	_ = agent.RunTurn(leaseCtx, prepared, func(event string, data any) error {
		if event == "done" {
			// 先释放在途标记与会话租约，再发出 done，避免客户端收到 done 后立即重放/发下一轮撞上 RESOURCE_BUSY。
			s.clearActive(turnID)
			releaseTurn()
		}
		err := s.write(wsOutbound{
			Type: "turn.event", TurnID: turnID, ConversationID: conversationID, Event: event, Data: data,
		})
		if err == nil && event == "done" {
			doneSent = true
		}
		return err
	})
	if !doneSent && ctx.Err() == nil {
		// 正常情况下被接受的回合都会以 done 结束；若事件写失败且连接尚未取消，主动关闭让客户端重连。
		s.closeWith(wsCloseProtocol, "turn closed without done")
	}
}

func wsOriginAllowed(r *http.Request) bool {
	raw := strings.TrimSpace(r.Header.Get("Origin"))
	if raw == "" {
		return true
	}
	allowed := config.S.CORSOrigins
	if len(allowed) == 0 {
		return true
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	origin := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
	host := strings.ToLower(parsed.Host)
	for _, a := range allowed {
		if a == origin {
			return true
		}
	}
	for _, a := range allowed {
		la := strings.ToLower(a)
		if la == "*" || la == host || (strings.HasPrefix(la, ".") && strings.HasSuffix(host, la)) {
			return true
		}
	}
	return false
}
