// Package web 是 Gin 之上的薄封装，复刻原 FastAPI 的请求处理语义：
//
//   - 依赖（Dep）按声明顺序先执行（项目 → 鉴权 → 角色 → 其他），依赖报错立即返回；
//   - 之后路径 / 查询 / 请求头 / 请求体参数统一校验，所有错误合并为一次 422 VALIDATION_ERROR；
//   - 处理函数返回后先提交请求事务，再写出响应（返回 2xx 时写库已可见）；出错则回滚。
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/idempotency"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
)

// Ctx 是一次请求的处理上下文。
type Ctx struct {
	*gin.Context
	DB *db.Session

	// 鉴权依赖填充（未登录接口为 nil / 0）。
	User   any // *model.User（管理端 / 小程序统一用户），由 auth 包写入
	UserID int64

	// 已解析的项目（require_current_project / 小程序项目解析写入）。
	ProjectID int64

	pending *pendingResponse
	errs    []FieldError
	// 请求体缓存（多次读取）
	bodyRead bool
	body     []byte
	bodyErr  error

	// 幂等：本次请求占用的键与请求体指纹；replayed 表示响应来自 Redis 重放。
	idem     *idempotencyRequest
	replayed bool
}

type idempotencyRequest struct {
	key         string
	requestHash string
}

type pendingResponse struct {
	status      int
	body        []byte
	contentType string
	write       func(w gin.ResponseWriter) error
	headers     map[string]string
	filePath    string
	fileName    string
	fileType    string
}

// Dep 是一个依赖：按声明顺序执行，返回错误则终止请求。
type Dep func(c *Ctx) error

// HandlerFunc 是业务处理函数。
type HandlerFunc func(c *Ctx) error

// StreamHandlerFunc 是流式响应处理函数（SSE 等）：依赖通过后请求事务已提交并关闭，
// 处理函数直接向 ResponseWriter 写入并自行 flush，不能使用 c.DB。
type StreamHandlerFunc func(c *Ctx, w gin.ResponseWriter) error

// Std 返回请求的标准 context（携带 DB 耗时统计等）。
func (c *Ctx) Std() context.Context { return c.Request.Context() }

// ---------------- 响应 ----------------

// JSON 登记 JSON 响应（提交事务后再写出）。
func (c *Ctx) JSON(status int, v any) error {
	body, err := jtype.Marshal(v)
	if err != nil {
		return err
	}
	c.pending = &pendingResponse{status: status, body: body, contentType: "application/json", write: func(w gin.ResponseWriter) error {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(status)
		_, err := w.Write(body)
		return err
	}}
	return nil
}

// OK 是 JSON(200, v) 的简写。
func (c *Ctx) OK(v any) error { return c.JSON(http.StatusOK, v) }

// Created 是 JSON(201, v) 的简写。
func (c *Ctx) Created(v any) error { return c.JSON(http.StatusCreated, v) }

// NoContent 登记 204 空响应。
func (c *Ctx) NoContent() error {
	c.pending = &pendingResponse{status: http.StatusNoContent, write: func(w gin.ResponseWriter) error {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}}
	return nil
}

// Bytes 登记二进制响应。
func (c *Ctx) Bytes(status int, contentType string, data []byte, headers map[string]string) error {
	c.pending = &pendingResponse{status: status, body: data, contentType: contentType, write: func(w gin.ResponseWriter) error {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.WriteHeader(status)
		_, err := w.Write(data)
		return err
	}}
	return nil
}

// Redirect 登记重定向（默认 307，与 Starlette RedirectResponse 一致）。
func (c *Ctx) Redirect(status int, location string, headers map[string]string) error {
	if status == 0 {
		status = http.StatusTemporaryRedirect
	}
	c.pending = &pendingResponse{status: status, write: func(w gin.ResponseWriter) error {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.Header().Set("Location", location)
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(status)
		return nil
	}}
	return nil
}

// File 登记文件下载响应（等价 Starlette FileResponse：附件名按 RFC 5987 编码）。
func (c *Ctx) File(path, filename, mediaType string, headers map[string]string) error {
	c.pending = &pendingResponse{status: http.StatusOK, filePath: path, fileName: filename, fileType: mediaType, headers: headers}
	return nil
}

// ContentDisposition 复刻 Starlette 的 Content-Disposition 生成规则。
func ContentDisposition(dispositionType, filename string) string {
	quoted := PyQuote(filename, "/")
	if quoted != filename {
		return fmt.Sprintf("%s; filename*=utf-8''%s", dispositionType, quoted)
	}
	return fmt.Sprintf(`%s; filename="%s"`, dispositionType, filename)
}

// PyQuote 等价 Python urllib.parse.quote(s, safe)。
func PyQuote(s, safe string) string {
	const always = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-~"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if strings.IndexByte(always, ch) >= 0 || strings.IndexByte(safe, ch) >= 0 {
			b.WriteByte(ch)
		} else {
			fmt.Fprintf(&b, "%%%02X", ch)
		}
	}
	return b.String()
}

func writeFile(c *gin.Context, p *pendingResponse) error {
	f, err := os.Open(p.filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	h := c.Writer.Header()
	for k, v := range p.headers {
		h.Set(k, v)
	}
	mediaType := p.fileType
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	if strings.HasPrefix(mediaType, "text/") && !strings.Contains(mediaType, "charset") {
		mediaType += "; charset=utf-8"
	}
	h.Set("Content-Type", mediaType)
	if p.fileName != "" {
		h.Set("Content-Disposition", ContentDisposition("attachment", p.fileName))
	}
	h.Set("Last-Modified", st.ModTime().UTC().Format(http.TimeFormat))
	h.Set("Accept-Ranges", "bytes")
	// Starlette FileResponse 不做条件请求（总是 200），去掉条件头避免标准库返回 304。
	for _, k := range []string{"If-None-Match", "If-Modified-Since", "If-Match", "If-Unmodified-Since"} {
		c.Request.Header.Del(k)
	}
	http.ServeContent(c.Writer, c.Request, filepath.Base(p.filePath), st.ModTime(), f)
	return nil
}

// ---------------- 执行 ----------------

// H 把处理函数与依赖包装成 gin.HandlerFunc。
func H(fn HandlerFunc, deps ...Dep) gin.HandlerFunc {
	return func(g *gin.Context) {
		c := &Ctx{Context: g, DB: db.NewSession(g.Request.Context())}
		defer c.DB.Close()
		err := run(c, fn, deps)
		if err != nil {
			abortIdempotency(c)
			c.DB.Rollback()
			WriteError(g, err)
			return
		}
		if c.pending == nil {
			_ = c.NoContent()
		}
		if err := c.DB.Commit(); err != nil {
			abortIdempotency(c)
			WriteError(g, err)
			return
		}
		completeIdempotency(c)
		p := c.pending
		if p.filePath != "" {
			if err := writeFile(g, p); err != nil {
				WriteError(g, err)
			}
			return
		}
		_ = p.write(g.Writer)
	}
}

func runDeps(c *Ctx, deps []Dep) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok && isAbortErr(e) {
				err = e
				return
			}
			err = &panicError{value: r}
		}
	}()
	for _, d := range deps {
		if err := d(c); err != nil {
			return err
		}
	}
	return nil
}

func run(c *Ctx, fn HandlerFunc, deps []Dep) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok && isAbortErr(e) {
				err = e
				return
			}
			err = &panicError{value: r}
		}
	}()
	if err := runDeps(c, deps); err != nil {
		return err
	}
	// 依赖通过后再做幂等检查：此时项目、用户与请求体都已确定。
	if replay, err := beginIdempotency(c); err != nil {
		return err
	} else if replay {
		return nil
	}
	return fn(c)
}

// HStream 把流式处理函数与依赖包装成 gin.HandlerFunc。
// 依赖执行成功后先提交并关闭请求事务，再进入流式处理；响应开始后发生的错误由处理函数自行写入 SSE 错误事件。
func HStream(fn StreamHandlerFunc, deps ...Dep) gin.HandlerFunc {
	return func(g *gin.Context) {
		c := &Ctx{Context: g, DB: db.NewSession(g.Request.Context())}
		if err := runDeps(c, deps); err != nil {
			c.DB.Rollback()
			c.DB.Close()
			WriteError(g, err)
			return
		}
		if err := c.DB.Commit(); err != nil {
			c.DB.Rollback()
			c.DB.Close()
			WriteError(g, err)
			return
		}
		c.DB.Close()
		c.DB = nil
		defer func() {
			if r := recover(); r != nil {
				if !g.Writer.Written() {
					WriteError(g, &panicError{value: r})
				}
			}
		}()
		if err := fn(c, g.Writer); err != nil && !g.Writer.Written() {
			WriteError(g, err)
		}
	}
}

// ---------------- 幂等 ----------------

// IdempotencyStore 是幂等记录存储；由 app.New 注入，测试可替换。
type IdempotencyStore interface {
	Begin(ctx context.Context, key, requestHash string) (idempotency.State, *idempotency.StoredResponse, error)
	Complete(ctx context.Context, key, requestHash string, resp idempotency.StoredResponse) error
	Abort(ctx context.Context, key, requestHash string) error
}

var idempotencyStore IdempotencyStore

// SetIdempotencyStore 注入幂等存储（启动时调用一次；传 nil 关闭幂等）。
func SetIdempotencyStore(store IdempotencyStore) { idempotencyStore = store }

// IdempotentReplayHeader 标记本次响应来自幂等重放。
const IdempotentReplayHeader = "Idempotent-Replay"

// maxIdempotentBodyBytes：请求体超过该值不做幂等（避免把大请求整个读进内存；覆盖默认 10MB 图片上传）。
const maxIdempotentBodyBytes = 32 << 20

// 幂等键格式：1-64 位可见 ASCII 字符（不含空白 / 控制字符）。
const maxIdempotencyKeyLen = 64

// ValidateIdempotencyKey 校验幂等键格式；HTTP 写请求头与 WebSocket 回合 turn_id 共用同一规则。
func ValidateIdempotencyKey(raw string) (string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", apperr.New("IDEMPOTENCY_KEY_REQUIRED", "写请求必须携带 Idempotency-Key 请求头").WithStatus(400)
	}
	if len(key) > maxIdempotencyKeyLen || !validIdempotencyKey(key) {
		return "", apperr.New("IDEMPOTENCY_KEY_INVALID", "Idempotency-Key 格式无效：仅支持 1-64 位可见 ASCII 字符").WithStatus(400)
	}
	return key, nil
}

// RequireIdempotencyKey 校验并返回写请求的 Idempotency-Key。
// 所有非安全方法（POST/PUT/PATCH/DELETE）都必须携带；流式接口也复用同一规则做轮次幂等键。
func RequireIdempotencyKey(c *Ctx) (string, error) {
	return ValidateIdempotencyKey(c.GetHeader("Idempotency-Key"))
}

func validIdempotencyKey(key string) bool {
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

// idempotencyExemptPath：MCP JSON-RPC 传输端点与测试钩子不参与 HTTP 幂等。
// 流式智能体消息走 HStream，自行读取 Idempotency-Key 作为轮次幂等键。
func idempotencyExemptPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/mcp") || strings.Contains(path, "/__test__/") || strings.HasPrefix(path, "/__test__/")
}

// canonicalMultipartBody 去掉 multipart 边界差异后的请求体指纹材料：
// 每次重试的 boundary 可能不同，不能直接哈希原始字节，否则同键重放会被误判为请求体不同。
func canonicalMultipartBody(contentType string, body []byte) ([]byte, bool) {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.HasPrefix(strings.ToLower(mediaType), "multipart/") {
		return nil, false
	}
	boundary := params["boundary"]
	if boundary == "" {
		return nil, false
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	h := sha256.New()
	writeField := func(values ...string) {
		for _, v := range values {
			h.Write([]byte(v))
			h.Write([]byte{0})
		}
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, false
		}
		writeField(part.FormName(), part.FileName(), part.Header.Get("Content-Type"))
		if _, err := io.Copy(h, part); err != nil {
			return nil, false
		}
		h.Write([]byte{0})
	}
	return h.Sum(nil), true
}

func idempotentMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// beginIdempotency 在依赖执行后占用幂等键；replay=true 表示已写好重放响应，跳过处理函数。
func beginIdempotency(c *Ctx) (replay bool, err error) {
	if idempotencyStore == nil || !idempotentMethod(c.Request.Method) {
		return false, nil
	}
	path := c.Request.URL.Path
	if idempotencyExemptPath(path) {
		return false, nil
	}
	rawKey, err := RequireIdempotencyKey(c)
	if err != nil {
		return false, err
	}
	body, bodyErr := c.RawBody()
	if bodyErr != nil {
		return false, bodyErr
	}
	if len(body) > maxIdempotentBodyBytes {
		// 超出幂等指纹上限（例如超过 32MB 的上传）：fail-open 照常处理，避免把大请求整体读进内存。
		slog.Warn("idempotency skipped: request body too large", "size", len(body), "request_id", RequestID(c.Context))
		return false, nil
	}
	hashBody := body
	if strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "multipart/") {
		if canonical, ok := canonicalMultipartBody(c.GetHeader("Content-Type"), body); ok {
			hashBody = canonical
		}
	}
	query := c.Request.URL.Query().Encode()
	requestHash := idempotency.RequestHash(c.Request.Method, path, query, hashBody)
	key := idempotency.Key(c.ProjectID, c.UserID, c.Request.Method, path, rawKey)
	state, stored, beginErr := idempotencyStore.Begin(c.Std(), key, requestHash)
	if beginErr != nil {
		// Redis 故障：fail-open，照常处理请求（/health 会暴露依赖故障）。
		slog.Warn("idempotency begin failed, proceeding without dedup", "error", beginErr, "request_id", RequestID(c.Context))
		return false, nil
	}
	switch state {
	case idempotency.StateProcessing:
		c.Header("Retry-After", "1")
		return false, apperr.New("REQUEST_IN_PROGRESS", "上一次提交还在处理中，请稍后重试").WithStatus(409)
	case idempotency.StateKeyReused:
		return false, apperr.New("IDEMPOTENCY_KEY_REUSED", "该请求标识已用于另一次提交，请刷新页面后重试").WithStatus(409)
	case idempotency.StateDone:
		if stored == nil {
			return false, nil
		}
		bodyBytes := stored.Body
		if stored.Encrypted {
			dec := security.DecryptSecret(string(stored.Body))
			if dec == nil {
				// 密钥轮换 / 记录损坏：不要把损坏的数据当作成功响应返回。
				return false, apperr.New("CACHE_UNAVAILABLE", "幂等响应记录无法读取，请重试").WithStatus(503)
			}
			bodyBytes = []byte(*dec)
		}
		c.replayed = true
		c.Header(IdempotentReplayHeader, "true")
		c.pending = &pendingResponse{
			status:      stored.Status,
			body:        bodyBytes,
			contentType: stored.ContentType,
			write: func(w gin.ResponseWriter) error {
				if stored.ContentType != "" {
					w.Header().Set("Content-Type", stored.ContentType)
				}
				w.Header().Set("Content-Length", strconv.Itoa(len(bodyBytes)))
				w.WriteHeader(stored.Status)
				if len(bodyBytes) == 0 {
					return nil
				}
				_, err := w.Write(bodyBytes)
				return err
			},
		}
		return true, nil
	default:
		c.idem = &idempotencyRequest{key: key, requestHash: requestHash}
		return false, nil
	}
}

// completeIdempotency 在事务提交后保存响应；Redis 故障只记日志，不影响已成功的业务。
func completeIdempotency(c *Ctx) {
	if idempotencyStore == nil || c.idem == nil || c.replayed || c.pending == nil || c.pending.filePath != "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Std()), 2*time.Second)
	defer cancel()
	resp := idempotency.StoredResponse{
		Status:      c.pending.status,
		ContentType: c.pending.contentType,
	}
	if len(c.pending.body) > 0 {
		// 响应体加密后再落 Redis：登录 / 用户管理等响应包含长期令牌或访问令牌。
		resp.Body = []byte(security.EncryptSecret(string(c.pending.body)))
		resp.Encrypted = true
	}
	if err := idempotencyStore.Complete(ctx, c.idem.key, c.idem.requestHash, resp); err != nil {
		slog.Warn("idempotency complete failed", "error", err, "request_id", RequestID(c.Context))
	}
}

// abortIdempotency 在失败 / 回滚时释放占位，让修正后的重试可以继续。
func abortIdempotency(c *Ctx) {
	if idempotencyStore == nil || c.idem == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Std()), 2*time.Second)
	defer cancel()
	if err := idempotencyStore.Abort(ctx, c.idem.key, c.idem.requestHash); err != nil {
		slog.Warn("idempotency abort failed", "error", err, "request_id", RequestID(c.Context))
	}
	c.idem = nil
}

type panicError struct{ value any }

func (p *panicError) Error() string { return fmt.Sprintf("panic: %v", p.value) }

func isAbortErr(error) bool { return false }

// ---------------- 错误响应 ----------------

const (
	RequestIDKey     = "request_id"
	UsernameKey      = "username"
	HeaderProjectKey = "header_project_id"
)

// ErrorBody 是统一错误响应体。
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Details   any    `json:"details"`
	RequestID string `json:"request_id"`
}

// RequestID 返回本次请求的 request_id。
func RequestID(g *gin.Context) string {
	if v, ok := g.Get(RequestIDKey); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return "unknown"
}

// WriteErrorBody 输出统一错误体。
func WriteErrorBody(g *gin.Context, status int, code, message string, details any) {
	if details == nil {
		details = map[string]any{}
	}
	if m, ok := details.(map[string]any); ok && m == nil {
		details = map[string]any{}
	}
	body, _ := jtype.Marshal(ErrorBody{Code: code, Message: message, Details: details, RequestID: RequestID(g)})
	g.Writer.Header().Set("Content-Type", "application/json")
	g.Writer.Header().Set("Content-Length", strconv.Itoa(len(body)))
	g.Writer.WriteHeader(status)
	_, _ = g.Writer.Write(body)
	g.Abort()
}

// WriteError 把任意错误映射为统一错误体（对应原 exception_handlers.py）。
func WriteError(g *gin.Context, err error) {
	var ae *apperr.Error
	var ve *ValidationError
	rid := RequestID(g)
	switch {
	case errors.As(err, &ae):
		WriteErrorBody(g, ae.Status, ae.Code, ae.Message, ae.Details)
	case errors.As(err, &ve):
		WriteErrorBody(g, 422, "VALIDATION_ERROR", "请求参数校验失败", map[string]any{"errors": ve.Errors})
	case db.IsDataError(err):
		slog.Warn(fmt.Sprintf("database data error request_id=%s error=%v", rid, err))
		// 数据库兜底无法定位到具体字段，但仍按契约返回 errors 数组（空数组表示没有字段级详情）。
		WriteErrorBody(g, 422, "VALIDATION_ERROR", "请求参数校验失败", map[string]any{"errors": []any{}})
	case db.IsIntegrity(err):
		slog.Warn(fmt.Sprintf("database integrity error request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 409, "DATA_CONFLICT", "数据约束冲突", nil)
	case db.IsQueryError(err):
		slog.Error(fmt.Sprintf("database query error request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 500, "DATABASE_QUERY_ERROR", "数据库查询执行失败，请联系管理员", debugErrorDetails(err))
	case db.IsConnectionError(err):
		slog.Error(fmt.Sprintf("database unavailable request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 503, "DATABASE_UNAVAILABLE", "数据库暂时不可用，请稍后重试", nil)
	case db.IsDBError(err):
		slog.Error(fmt.Sprintf("database error request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 500, "DATABASE_ERROR", "数据库操作失败，请联系管理员", nil)
	case isUnavailable(err):
		slog.Error(fmt.Sprintf("database unavailable request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 503, "DATABASE_UNAVAILABLE", "数据库暂时不可用，请稍后重试", nil)
	default:
		slog.Error(fmt.Sprintf("unexpected server error request_id=%s error=%v", rid, err))
		WriteErrorBody(g, 500, "INTERNAL_SERVER_ERROR", "服务内部异常，请联系管理员", debugErrorDetails(err))
	}
}

// debugErrorDetails 只在测试钩子开启时把底层错误带进响应，便于契约测试定位 SQL / panic；生产不返回。
func debugErrorDetails(err error) any {
	if os.Getenv("APP_TEST_HOOKS") != "1" {
		return nil
	}
	return map[string]any{"error": err.Error()}
}

func isUnavailable(err error) bool {
	if errors.Is(err, sql.ErrConnDone) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	msg := err.Error()
	for _, s := range []string{"connection refused", "invalid connection", "bad connection", "broken pipe", "i/o timeout", "no such host", "driver: bad connection"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// ---------------- 请求体 ----------------

// RawBody 读取（并缓存）请求体。
func (c *Ctx) RawBody() ([]byte, error) {
	if !c.bodyRead {
		c.bodyRead = true
		if c.Request.Body != nil {
			c.body, c.bodyErr = io.ReadAll(c.Request.Body)
			c.Request.Body = io.NopCloser(bytes.NewReader(c.body))
		}
	}
	return c.body, c.bodyErr
}

// ---------------- 便捷 ----------------

// SetUsername 记录访问日志中的用户名。
func (c *Ctx) SetUsername(name string) { c.Set(UsernameKey, name) }

// Now 便于测试替换。
var Now = func() time.Time { return time.Now().UTC() }

// QueryValues 返回原始查询参数。
func (c *Ctx) QueryValues() url.Values { return c.Request.URL.Query() }
