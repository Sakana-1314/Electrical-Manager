// Package auth 对应原 core/permissions.py：管理端 / 小程序鉴权、权限校验（RBAC）、项目上下文依赖。
package auth

import (
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/web"
)

const (
	keyRegAppID    = "auth.reg_app_id"
	keyRegOpenID   = "auth.reg_openid"
	keyProjectDone = "auth.project_resolved"
	keyPermissions = "auth.permissions"
)

// bearerToken 复刻 FastAPI HTTPBearer(auto_error=False)：返回 Bearer 凭证，不是 Bearer 时为 ""。
func bearerToken(c *web.Ctx) string {
	authz := c.GetHeader("Authorization")
	if authz == "" {
		return ""
	}
	scheme, param, _ := strings.Cut(authz, " ")
	if scheme == "" || param == "" {
		return ""
	}
	if strings.ToLower(scheme) != "bearer" {
		return ""
	}
	return param
}

// MarkLastUsed 登录成功后刷新最近使用时间：网页密码登录与小程序登录共用。
// 刻意不自增 version（登录不改变用户资料，乐观锁只保护管理端编辑）。
func MarkLastUsed(s *db.Session, u *model.User) error {
	now := time.Now().UTC()
	if _, err := s.Exec("UPDATE app_user SET last_used_at = ?, updated_at = ? WHERE id = ?", now, now, u.ID); err != nil {
		return err
	}
	u.LastUsedAt = &now
	u.UpdatedAt = now
	return nil
}

// GetUser 按主键读取管理端用户（不存在返回 nil）。
func GetUser(s *db.Session, id int64) (*model.User, error) {
	var u model.User
	ok, err := s.Find(&u, "SELECT "+model.ColsUser+" FROM app_user WHERE id = ?", id)
	if err != nil || !ok {
		return nil, err
	}
	return &u, nil
}

// FindUserByAPIToken 按令牌哈希查找用户。
func FindUserByAPIToken(s *db.Session, token string) (*model.User, error) {
	if len([]rune(token)) != 36 {
		return nil, nil
	}
	var u model.User
	ok, err := s.Find(&u, "SELECT "+model.ColsUser+" FROM app_user WHERE api_token_hash = ?", security.SHA256Hex(token))
	if err != nil || !ok {
		return nil, err
	}
	return &u, nil
}

func authenticateAPIToken(s *db.Session, token string) (*model.User, error) {
	u, err := FindUserByAPIToken(s, token)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.New("INVALID_TOKEN", "接口令牌无效").WithStatus(401)
	}
	return u, nil
}

// authenticateAccessJWT 解析统一访问令牌并加载用户；同时返回令牌过期时间（零值表示不过期，仅接口令牌）。
//
// 所有登录方式签发同一种 access 令牌；能做什么只看用户权限位，不区分客户端。
func authenticateAccessJWT(s *db.Session, raw string) (*model.User, time.Time, error) {
	invalid := apperr.New("INVALID_TOKEN", "登录凭证无效或已过期").WithStatus(401)
	claims, err := security.DecodeAccessToken(raw)
	if err != nil {
		return nil, time.Time{}, invalid
	}
	if tt, ok := claims["token_type"].(string); !ok || tt != security.TokenTypeAccess {
		return nil, time.Time{}, invalid
	}
	userID, ok := security.ClaimInt(claims, "sub")
	if !ok {
		return nil, time.Time{}, invalid
	}
	expUnix, ok := security.ClaimInt(claims, "exp")
	if !ok || expUnix <= 0 {
		return nil, time.Time{}, invalid
	}
	u, err := GetUser(s, userID)
	if err != nil {
		return nil, time.Time{}, err
	}
	if u == nil {
		return nil, time.Time{}, invalid
	}
	return u, time.Unix(expUnix, 0), nil
}

// AuthenticateToken 按裸令牌认证管理端用户：接口令牌（≤36 字符）或统一 access JWT。
// 返回令牌过期时间，接口令牌不过期时为零值。HTTP 依赖与 WebSocket 首帧鉴权共用。
func AuthenticateToken(s *db.Session, raw string) (*model.User, time.Time, error) {
	if raw == "" {
		return nil, time.Time{}, apperr.New("UNAUTHORIZED", "请先登录").WithStatus(401)
	}
	if len([]rune(raw)) <= 36 {
		u, err := authenticateAPIToken(s, raw)
		if err == nil {
			return u, time.Time{}, nil
		}
		// 长度像接口令牌但查不到：交给下面的 JWT 解析再试一次；其它错误（数据库等）直接返回。
		if ae, ok := err.(*apperr.Error); !ok || ae.Code != "INVALID_TOKEN" {
			return nil, time.Time{}, err
		}
	}
	return authenticateAccessJWT(s, raw)
}

// AuthenticateManagementUser 支持 X-API-Token、Bearer 接口令牌（≤36 字符）与 Bearer 统一 JWT。
func AuthenticateManagementUser(c *web.Ctx) (*model.User, error) {
	apiToken := c.GetHeader("X-API-Token")
	if apiToken != "" {
		u, _, err := AuthenticateToken(c.DB, apiToken)
		return u, err
	}
	raw := bearerToken(c)
	if raw == "" {
		return nil, apperr.New("UNAUTHORIZED", "请先登录").WithStatus(401)
	}
	u, _, err := AuthenticateToken(c.DB, raw)
	return u, err
}

// CurrentUser 依赖：管理端登录用户（同一请求内只解析一次）。
func CurrentUser(c *web.Ctx) error {
	if _, ok := c.User.(*model.User); ok {
		return nil
	}
	u, err := AuthenticateManagementUser(c)
	if err != nil {
		return err
	}
	c.User = u
	c.UserID = u.ID
	c.SetUsername(u.Username)
	return nil
}

// User 返回已鉴权的管理端用户（需先执行 CurrentUser 依赖）。
func User(c *web.Ctx) *model.User {
	u, _ := c.User.(*model.User)
	return u
}

// ---------------- 权限位 ----------------

// permissionsOf 当前登录用户的权限位图（整个请求内只算一次）。
// 权限直接存在 app_user.permissions（BIGINT 位图），按位判断；未登录 / 解析失败按无权限处理（fail-closed）。
func permissionsOf(c *web.Ctx) domain.Permission {
	if v, ok := c.Get(keyPermissions); ok {
		return v.(domain.Permission)
	}
	var bits domain.Permission
	if u := User(c); u != nil {
		bits = domain.Permission(u.Permissions).Normalize()
	}
	c.Set(keyPermissions, bits)
	return bits
}

// HasPermission 当前登录用户是否拥有某权限位（需先执行 CurrentUser 依赖）。
func HasPermission(c *web.Ctx, perm domain.Permission) bool {
	return permissionsOf(c).Has(perm)
}

// HasPermissionIn 当前登录用户是否拥有列表中的任一权限位。
func HasPermissionIn(c *web.Ctx, perms ...domain.Permission) bool {
	bits := permissionsOf(c)
	for _, perm := range perms {
		if bits.Has(perm) {
			return true
		}
	}
	return false
}

// RequirePermission 依赖：登录用户且权限位图包含 perm，否则 403 PERMISSION_DENIED。
func RequirePermission(perm domain.Permission) web.Dep {
	return func(c *web.Ctx) error {
		if err := CurrentUser(c); err != nil {
			return err
		}
		if !HasPermission(c, perm) {
			return apperr.New("PERMISSION_DENIED", "没有执行此操作的权限").WithStatus(403)
		}
		return nil
	}
}

// RequireAnyPermission 依赖：登录用户且权限位图命中任一 perm（跨模块写操作用）。
func RequireAnyPermission(perms ...domain.Permission) web.Dep {
	return func(c *web.Ctx) error {
		if err := CurrentUser(c); err != nil {
			return err
		}
		if !HasPermissionIn(c, perms...) {
			return apperr.New("PERMISSION_DENIED", "没有执行此操作的权限").WithStatus(403)
		}
		return nil
	}
}

var (
	// SystemAdmin 系统管理：用户 / 项目 / 高级设置 / 附件池 / 分享链接。
	// 「超级管理员」不再是角色，系统管理与各功能读写位全开即等价于旧超级管理员。
	SystemAdmin     = RequirePermission(domain.PermSystemAdmin)
	WarehouseReader = RequirePermission(domain.PermWarehouseRead)
	WarehouseWriter = RequirePermission(domain.PermWarehouseWrite)
	// LiteReader / LiteWriter 二级库 Lite（lite_inventory）读取与导入：与二级库 Pro 是两套独立权限位。
	LiteReader     = RequirePermission(domain.PermLiteRead)
	LiteWriter     = RequirePermission(domain.PermLiteWrite)
	PurchaseReader = RequirePermission(domain.PermPurchaseRead)
	PurchaseWriter = RequirePermission(domain.PermPurchaseWrite)
	HuaxingReader  = RequirePermission(domain.PermHuaxingRead)
	// HuaxingWriter 华星总库存 Excel 导入：与「华星总库存查看」是独立权限位。
	HuaxingWriter = RequirePermission(domain.PermHuaxingWrite)
	HazardReader  = RequirePermission(domain.PermHazardRead)
	HazardWriter  = RequirePermission(domain.PermHazardWrite)
	LedgerReader  = RequirePermission(domain.PermLedgerRead)
	LedgerWriter  = RequirePermission(domain.PermLedgerWrite)
	WorkReader    = RequirePermission(domain.PermWorkRead)
	WorkWriter    = RequirePermission(domain.PermWorkWrite)
	// 检修作业：read / write 只管「自己提交的」；read_all / write_all 覆盖全部工单；
	// create 是独立的「报修登记」权限（带 read，但不自动带 write）。
	RepairReader    = RequirePermission(domain.PermRepairRead)
	RepairCreator   = RequirePermission(domain.PermRepairCreate)
	RepairWriter    = RequirePermission(domain.PermRepairWrite)
	RepairReaderAll = RequirePermission(domain.PermRepairReadAll)
	RepairWriterAll = RequirePermission(domain.PermRepairWriteAll)
	// RepairEditor 编辑 / 撤销 / 验收：自己的（repair:write）或全部（repair:write_all）。
	RepairEditor = RequireAnyPermission(domain.PermRepairWrite, domain.PermRepairWriteAll)
	// AIUser AI 能力：智能体对话。
	AIUser = RequirePermission(domain.PermAIUse)
	// AICapabilityReader 智能体能力目录 / 配置：管理端页面可由系统管理员访问，业务端仍需 ai:use。
	AICapabilityReader = RequireAnyPermission(domain.PermAIUse, domain.PermSystemAdmin)
	// FileWriter 各业务模块的写权限都能上传图片：图片是上传后拿 file_id 随整表提交的通用能力。
	FileWriter = RequireAnyPermission(
		domain.PermWarehouseWrite, domain.PermPurchaseWrite, domain.PermHazardWrite,
		domain.PermLedgerWrite, domain.PermWorkWrite,
		domain.PermRepairCreate, domain.PermRepairWrite, domain.PermRepairWriteAll,
	)
)

// ---------------- 项目 ----------------

// GetProject 按主键读取项目。
func GetProject(s *db.Session, id int64) (*model.Project, error) {
	var p model.Project
	ok, err := s.Find(&p, "SELECT "+model.ColsProject+" FROM project WHERE id = ?", id)
	if err != nil || !ok {
		return nil, err
	}
	return &p, nil
}

func checkProject(s *db.Session, id int64) (*model.Project, error) {
	p, err := GetProject(s, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.New("PROJECT_NOT_FOUND", "项目不存在").WithStatus(400)
	}
	if !p.Enabled {
		return nil, apperr.New("PROJECT_DISABLED", "项目已停用，请切换到其他项目").WithStatus(400)
	}
	return p, nil
}

// RequireProjectByID 校验项目存在且启用（WebSocket 连接级项目上下文复用同一规则）。
func RequireProjectByID(s *db.Session, id int64) (*model.Project, error) {
	return checkProject(s, id)
}

// projectParam 读取申购项目：只认业务查询参数 ?project_id=。
func projectParam(c *web.Ctx) (raw string, loc []any) {
	if value := strings.TrimSpace(c.Query("project_id")); value != "" {
		return value, []any{"query", "project_id"}
	}
	return "", []any{"query", "project_id"}
}

// OptionalProject 依赖：项目参数可选。缺失、空或 "all" 时进入系统上下文（跨全部项目查询）；
// 否则按 RequireProject 同样的规则校验并设置项目上下文。
func OptionalProject(c *web.Ctx) error {
	if _, done := c.Get(keyProjectDone); done {
		return nil
	}
	raw := strings.TrimSpace(c.Query("project_id"))
	if raw == "" || strings.EqualFold(raw, "all") {
		c.DB.SetSystem()
		c.ProjectID = 0
		c.Set(keyProjectDone, true)
		return nil
	}
	id, ok := web.ParseIntString(raw)
	if !ok {
		return &web.ValidationError{Errors: []web.FieldError{{
			Type: "int_parsing", Loc: []any{"query", "project_id"},
			Msg: "Input should be a valid integer, unable to parse string as an integer", Input: raw,
		}}}
	}
	p, err := checkProject(c.DB, id)
	if err != nil {
		return err
	}
	c.DB.SetProject(p.ID)
	c.ProjectID = p.ID
	c.Set(keyProjectDone, true)
	return nil
}

// RequireProject 依赖（申购业务接口）：校验 ?project_id= 并设为本请求的项目上下文。
// 缺项目 → 400 PROJECT_REQUIRED；不是整数 → 422；项目不存在 / 停用 → PROJECT_NOT_FOUND / PROJECT_DISABLED。
func RequireProject(c *web.Ctx) error {
	if _, done := c.Get(keyProjectDone); done {
		return nil
	}
	raw, loc := projectParam(c)
	if raw == "" {
		return apperr.ProjectRequired()
	}
	id, ok := web.ParseIntString(raw)
	if !ok {
		return &web.ValidationError{Errors: []web.FieldError{{
			Type: "int_parsing", Loc: loc,
			Msg: "Input should be a valid integer, unable to parse string as an integer", Input: raw,
		}}}
	}
	p, err := checkProject(c.DB, id)
	if err != nil {
		return err
	}
	c.DB.SetProject(p.ID)
	c.ProjectID = p.ID
	c.Set(keyProjectDone, true)
	return nil
}

// SystemScope 依赖：整个请求处于跨项目（系统）上下文（附件管理 / 清理等全局附件池接口）。
func SystemScope(c *web.Ctx) error {
	c.DB.SetSystem()
	return nil
}

// DefaultProject 默认项目：is_default 且启用；没有时退回第一个启用项目。
func DefaultProject(s *db.Session) (*model.Project, error) {
	var p model.Project
	ok, err := s.Find(&p, "SELECT "+model.ColsProject+" FROM project WHERE is_default = TRUE AND enabled = TRUE ORDER BY id LIMIT 1")
	if err != nil {
		return nil, err
	}
	if ok {
		return &p, nil
	}
	ok, err = s.Find(&p, "SELECT "+model.ColsProject+" FROM project WHERE enabled = TRUE ORDER BY id LIMIT 1")
	if err != nil || !ok {
		return nil, err
	}
	return &p, nil
}

// RequireDefaultProject 一个启用项目都没有时报 PROJECT_NOT_FOUND。
func RequireDefaultProject(s *db.Session) (*model.Project, error) {
	p, err := DefaultProject(s)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.New("PROJECT_NOT_FOUND", "系统里还没有可用项目，请在「管理控制台 → 项目管理」中创建").WithStatus(400)
	}
	return p, nil
}

// ---------------- 注册凭证 ----------------

// RegistrationCredential 依赖：注册凭证（微信登录后、完善资料前），写入 app_id / openid。
func RegistrationCredential(c *web.Ctx) error {
	raw := bearerToken(c)
	if raw == "" {
		return apperr.New("UNAUTHORIZED", "请先完成微信登录").WithStatus(401)
	}
	claims, err := security.DecodeAccessToken(raw)
	if err != nil {
		return apperr.New("INVALID_TOKEN", "注册凭证无效或已过期").WithStatus(401)
	}
	openid, appID, ok := registrationClaims(claims)
	if !ok {
		return apperr.New("INVALID_TOKEN", "注册凭证无效或已过期").WithStatus(401)
	}
	c.Set(keyRegAppID, appID)
	c.Set(keyRegOpenID, openid)
	return nil
}

// registrationClaims 校验 claims 是否为有效的注册凭证，返回 (openid, app_id, ok)。
func registrationClaims(claims map[string]any) (string, string, bool) {
	tt, _ := claims["token_type"].(string)
	if tt != security.TokenTypeRegistration {
		return "", "", false
	}
	openid, ok1 := security.ClaimString(claims, "sub")
	appID, ok2 := security.ClaimString(claims, "app_id")
	if !ok1 || !ok2 || openid == "" || appID == "" {
		return "", "", false
	}
	return openid, appID, true
}

// CurrentUserOrRegistration 依赖：已登录用户，或持有效注册凭证（仅用于注册页读取组织列表）。
// 注册凭证只能访问明确声明本依赖的接口，不能访问业务接口。
func CurrentUserOrRegistration(c *web.Ctx) error {
	if raw := bearerToken(c); raw != "" {
		if claims, err := security.DecodeAccessToken(raw); err == nil {
			if _, appID, ok := registrationClaims(claims); ok {
				openid, _, _ := registrationClaims(claims)
				c.Set(keyRegAppID, appID)
				c.Set(keyRegOpenID, openid)
				return nil
			}
		}
	}
	return CurrentUser(c)
}

// Registration 返回注册凭证中的 (app_id, openid)。
func Registration(c *web.Ctx) (string, string) {
	return c.GetString(keyRegAppID), c.GetString(keyRegOpenID)
}
