// Package system 是认证、用户（基础数据）、项目、备忘录、版本信息接口。
package system

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/cache"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/dictionary"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/memo"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/project"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

func Register(r *web.Router) {
	a := r.Group("/auth")
	a.POST("/login", login)
	a.POST("/refresh", refresh)
	a.GET("/me", me, auth.CurrentUser)
	a.GET("/me/api-token", myAPIToken, auth.CurrentUser)
	a.PATCH("/me/password", changeMyPassword, auth.CurrentUser)
	// 微信小程序登录 / 注册：与密码登录签发同一套 access + refresh 令牌对。
	a.POST("/wechat/login", wechatLogin)
	a.POST("/registration", registerProfile, auth.RegistrationCredential)
	// 登录交接码：小程序已登录用户换取一次性 code，网页用 code 换取完整会话。
	a.POST("/handoff-codes", createHandoffCode, auth.CurrentUser)
	a.POST("/handoff-codes/{code}/exchange", exchangeHandoffCode)
	// 扫码登录：会话存 Redis，创建 / 取码 / SSE 等待匿名；小程序确认需登录。
	a.POST("/qr-sessions", createQrSession)
	a.GET("/qr-sessions/{session_id}/code", qrSessionCode)
	a.GET("/qr-sessions/{session_id}/scheme", qrSessionScheme)
	a.Stream("GET", "/qr-sessions/{session_id}/events", qrSessionEvents)
	a.POST("/qr-sessions/{session_id}/confirm", confirmQrSession, auth.CurrentUser)
	// 油猴脚本「网页弹窗授权」：创建与轮询匿名（脚本在外部平台运行），确认需登录。
	// 服务端 Redis 会话中转：脚本轮询取走登录凭据，不依赖 window.opener。
	a.POST("/userscript-sessions", createUserScriptAuthSession)
	a.GET("/userscript-sessions/{session_id}", pollUserScriptAuthSession)
	a.POST("/userscript-sessions/{session_id}/confirm", confirmUserScriptAuthSession, auth.CurrentUser)
	registerTestHooks(r)
	if os.Getenv("APP_TEST_HOOKS") == "1" {
		// 测试钩子：把微信接口改投到本地桩服务（仅 APP_TEST_HOOKS=1 可调用）。
		r.POST("/__test__/mini-program/upstream", setWechatUpstream)
	}

	r.GET("/users", listUsers, auth.SystemAdmin)
	r.POST("/users", addUser, auth.SystemAdmin)
	r.PATCH("/users/{item_id}", editUser, auth.SystemAdmin)
	r.POST("/users/{item_id}/api-token/regenerate", regenerateToken, auth.SystemAdmin)
	r.POST("/users/{item_id}/merge", mergeUser, auth.SystemAdmin)
	r.DELETE("/users/{item_id}", removeUser, auth.SystemAdmin)
	registerThirdPartyAccounts(r)
	registerPushChannels(r)

	// 权限位目录：用户编辑界面的可勾选项（系统管理 + 各功能读写），只读。
	r.GET("/system/permissions", listPermissions, auth.SystemAdmin)

	m := r.Group("/memos")
	m.GET("", listMemos, auth.CurrentUser)
	m.POST("", createMemo, auth.CurrentUser)
	m.PATCH("/{memo_id}", updateMemo, auth.CurrentUser)
	m.DELETE("/{memo_id}", deleteMemo, auth.CurrentUser)

	r.GET("/system/version", version)
}

// RegisterProjects 项目管理路由（注册顺序靠后，与原版 openapi 顺序一致）。
func RegisterProjects(r *web.Router) {
	r.GET("/projects", listProjects, auth.CurrentUser)
	r.POST("/projects", addProject, auth.SystemAdmin)
	r.PATCH("/projects/{item_id}", editProject, auth.SystemAdmin)
	r.DELETE("/projects/{item_id}", removeProject, auth.SystemAdmin)
}

// ---------------- 认证 ----------------

func login(c *web.Ctx) error {
	p := c.Params()
	var data schema.LoginRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	// 限速键用客户端 IP：按用户名锁定会让攻击者用错误密码锁住别人的账号。
	// RealIP 优先取边缘代理覆盖的 CF-Connecting-IP / EO-Connecting-IP，避免拿到 Cloudflare 边缘 IP。
	clientIP := strings.TrimSpace(c.GetString(web.ClientIPKey))
	if clientIP == "" {
		clientIP = c.ClientIP()
	}
	key := clientIP
	ctx := c.Std()
	maxAttempts := config.S.LoginMaxAttempts
	lock := time.Duration(config.S.LoginLockMinutes) * time.Minute
	// 锁定预检查放在 DB 查询与 Argon2 之前，锁定期内不消耗 CPU / 内存。
	if retryAfter, locked := auth.LoginLimiter.Check(ctx, key, maxAttempts, lock); locked {
		retrySeconds := int((retryAfter + time.Second - 1) / time.Second)
		if retrySeconds < 1 {
			retrySeconds = 1
		}
		c.Header("Retry-After", strconv.Itoa(retrySeconds))
		slog.Warn("login blocked: too many failed attempts",
			"username", data.Username, "client_ip", clientIP, "request_id", web.RequestID(c.Context))
		return apperr.New("TOO_MANY_LOGIN_ATTEMPTS", "登录失败次数过多，请稍后再试").WithStatus(429)
	}
	// 人机验证放在数据库与 Argon2 之前：不让无效请求消耗密码校验 CPU，也避免没有通过挑战的请求
	// 进入失败计数（合法用户偶尔网络抖动不应该把整个出口 IP 锁掉）。
	if config.S.Turnstile.Enabled {
		turnstileToken := strings.TrimSpace(c.GetHeader(security.TurnstileHeader))
		err := security.VerifyTurnstile(ctx, turnstileToken, security.TurnstileConfig{
			Secret:    config.S.Turnstile.Secret,
			Action:    security.TurnstileAction,
			Hostnames: config.S.Turnstile.Hostnames,
			ClientIP:  clientIP,
		})
		if err != nil {
			slog.Warn("login turnstile failed",
				"username", data.Username, "client_ip", clientIP, "request_id", web.RequestID(c.Context),
				"error", err)
			return apperr.New("TURNSTILE_FAILED", "请完成人机验证后重试").WithStatus(403)
		}
	}
	u, err := dictionary.FindByUsername(c.DB, data.Username)
	if err != nil {
		return err
	}
	valid := false
	if u != nil && u.PasswordHash != "" {
		valid = security.VerifyPassword(data.Password, u.PasswordHash)
	} else {
		// 用户不存在或小程序来源用户没有密码：用同 Argon2 参数的假哈希走一次等价开销的校验，
		// 让两种情况与「密码错误」在耗时上不可区分。
		_ = security.VerifyPassword(data.Password, security.DummyPasswordHash())
	}
	if !valid || u == nil {
		locked := auth.LoginLimiter.RecordFailure(ctx, key, maxAttempts, lock)
		slog.Warn("login failed",
			"username", data.Username, "client_ip", clientIP, "request_id", web.RequestID(c.Context),
			"locked", locked)
		return apperr.New("INVALID_CREDENTIALS", "用户名或密码错误").WithStatus(401)
	}
	auth.LoginLimiter.Reset(ctx, key)
	if err := auth.MarkLastUsed(c.DB, u); err != nil {
		return err
	}
	read, err := dictionary.UserRead(c.DB, u)
	if err != nil {
		return err
	}
	return c.OK(schema.LoginResponse{
		AccessToken:  security.CreateAccessToken(u.ID),
		RefreshToken: security.CreateRefreshToken(u.ID, u.Version),
		TokenType:    "Bearer",
		User:         read,
	})
}

func refresh(c *web.Ctx) error {
	p := c.Params()
	var data schema.RefreshTokenRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	invalid := apperr.New("INVALID_REFRESH_TOKEN", "续期凭证无效或已过期").WithStatus(401)
	claims, err := security.DecodeAccessToken(data.RefreshToken)
	if err != nil {
		return invalid
	}
	if tt, _ := claims["token_type"].(string); tt != security.TokenTypeRefresh {
		return invalid
	}
	userID, ok1 := security.ClaimInt(claims, "sub")
	tokenVersion, ok2 := security.ClaimInt(claims, "version")
	if !ok1 || !ok2 {
		return invalid
	}
	u, err := auth.GetUser(c.DB, userID)
	if err != nil {
		return err
	}
	if u == nil || u.Version != tokenVersion {
		return invalid
	}
	return c.OK(schema.TokenPairResponse{
		AccessToken:  security.CreateAccessToken(u.ID),
		RefreshToken: security.CreateRefreshToken(u.ID, u.Version),
		TokenType:    "Bearer",
	})
}

func me(c *web.Ctx) error {
	read, err := dictionary.UserRead(c.DB, auth.User(c))
	if err != nil {
		return err
	}
	return c.OK(read)
}

// myAPIToken 当前用户读取自己的接口令牌（用于复制 MCP 地址）；从未生成过时自动创建一次。
func myAPIToken(c *web.Ctx) error {
	u, err := dictionary.EnsureSelfAPIToken(c.DB, auth.User(c).ID)
	if err != nil {
		return err
	}
	return c.OK(u.Read())
}

// changeMyPassword 当前用户修改密码：只能改密码，不能改姓名 / 部门等资料。
func changeMyPassword(c *web.Ctx) error {
	p := c.Params()
	var data schema.PasswordChangeRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	if err := dictionary.ChangeOwnPassword(c.DB, auth.User(c).ID, data.NewPassword); err != nil {
		return err
	}
	return c.NoContent()
}

// ---------------- 权限位目录 ----------------

func listPermissions(c *web.Ctx) error {
	return c.OK(schema.PermissionCatalogRead())
}

// ---------------- 用户 ----------------

func listUsers(c *web.Ctx) error {
	p := c.Params()
	page, size := p.Page()
	keyword := p.QueryStr("keyword", "")
	organizationID := p.QueryIntPtr("organization_id", "ge=1")
	if err := p.Err(); err != nil {
		return err
	}
	items, total, err := dictionary.ListUsers(c.DB, keyword, organizationID, page, size)
	if err != nil {
		return err
	}
	out := make([]schema.UserApiTokenRead, len(items))
	for i := range items {
		out[i] = items[i].Read()
	}
	return c.OK(schema.NewPage(out, page, size, total))
}

func addUser(c *web.Ctx) error {
	p := c.Params()
	var data schema.UserCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	u, err := dictionary.CreateUser(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(u.Read())
}

func editUser(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	var data schema.UserUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	u, err := dictionary.UpdateUser(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(u.Read())
}

func regenerateToken(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	var data schema.UserApiTokenRegenerate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	u, err := dictionary.RegenerateAPIToken(c.DB, id, data.Version)
	if err != nil {
		return err
	}
	return c.OK(u.Read())
}

// mergeUser 把 source 账号并入路径里的 target 账号：目标保留资料，角色取并集，微信身份随迁，来源账号删除。
func mergeUser(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	var data schema.UserMergeRequest
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	u, err := dictionary.MergeUsers(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(u.Read())
}

func removeUser(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := dictionary.DeleteUser(c.DB, id, c.UserID); err != nil {
		return err
	}
	return c.NoContent()
}

// ---------------- 项目 ----------------

func listProjects(c *web.Ctx) error {
	out, err := cache.GetOrLoad(c.Std(), project.ProjectsCacheScope, 5*time.Minute,
		func(context.Context) ([]schema.ProjectRead, error) {
			items, err := project.List(c.DB)
			if err != nil {
				return nil, err
			}
			out := make([]schema.ProjectRead, len(items))
			for i := range items {
				out[i] = schema.NewProjectRead(&items[i])
			}
			return out, nil
		})
	if err != nil {
		return err
	}
	return c.OK(out)
}

func addProject(c *web.Ctx) error {
	p := c.Params()
	data := schema.ProjectCreate{Enabled: true}
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := project.Create(c.DB, data)
	if err != nil {
		return err
	}
	return c.Created(schema.NewProjectRead(item))
}

func editProject(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("item_id")
	var data schema.ProjectUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	item, err := project.Update(c.DB, id, data)
	if err != nil {
		return err
	}
	return c.OK(schema.NewProjectRead(item))
}

func removeProject(c *web.Ctx) error {
	p := c.Params()
	ifMatch := p.IfMatch()
	id := p.PathInt("item_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := project.Delete(c.DB, id, ifMatch); err != nil {
		return err
	}
	return c.NoContent()
}

// ---------------- 备忘录 ----------------

func listMemos(c *web.Ctx) error {
	items, err := memo.List(c.DB, c.UserID)
	if err != nil {
		return err
	}
	out := make([]schema.MemoRead, len(items))
	for i := range items {
		out[i] = schema.NewMemoRead(&items[i])
	}
	return c.OK(out)
}

func createMemo(c *web.Ctx) error {
	p := c.Params()
	var data schema.MemoCreate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	m, err := memo.Create(c.DB, c.UserID, data)
	if err != nil {
		return err
	}
	return c.Created(schema.NewMemoRead(m))
}

func updateMemo(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("memo_id")
	var data schema.MemoUpdate
	p.Body(&data)
	if err := p.Err(); err != nil {
		return err
	}
	m, err := memo.Update(c.DB, id, c.UserID, data)
	if err != nil {
		return err
	}
	return c.OK(schema.NewMemoRead(m))
}

func deleteMemo(c *web.Ctx) error {
	p := c.Params()
	id := p.PathInt("memo_id")
	if err := p.Err(); err != nil {
		return err
	}
	if err := memo.Delete(c.DB, id, c.UserID); err != nil {
		return err
	}
	return c.NoContent()
}

// ---------------- 版本 ----------------

func version(c *web.Ctx) error {
	return c.OK(schema.VersionInfoRead{AppName: config.S.AppName, Version: "1.0.0", Commit: config.S.GitSHA, BuildTime: config.S.BuildTime})
}
