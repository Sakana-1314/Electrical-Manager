// Package dictionary 对应原 services/dictionary_service.py：管理端用户维护与接口令牌回显。
// 用户权限直接存 app_user.permissions 位图（见 domain.PermissionCatalog），不再有角色表。
package dictionary

import (
	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/organization"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/thirdparty"
)

// UserWithToken 是带明文令牌回显的用户（OrganizationName 由列表 / 详情查询填充）。
type UserWithToken struct {
	model.User
	OrganizationName       string
	APIToken               *string
	ThirdPartyAccountCount int64
}

// FindByUsername 按用户名查用户（登录鉴权用；不存在返回 nil, nil）。
// 放在用户域内，避免 API 层直接写 app_user 的 SQL。
func FindByUsername(s *db.Session, username string) (*model.User, error) {
	var u model.User
	ok, err := s.Find(&u, "SELECT "+model.ColsUser+" FROM app_user WHERE username = ?", username)
	if err != nil || !ok {
		return nil, err
	}
	return &u, nil
}

func (u *UserWithToken) Read() schema.UserApiTokenRead {
	read := schema.NewUserRead(&u.User)
	read.OrganizationName = u.OrganizationName
	read.ThirdPartyAccountCount = u.ThirdPartyAccountCount
	return schema.UserApiTokenRead{UserRead: read, APIToken: u.APIToken}
}

// issueAPIToken 生成新令牌：库中存哈希 + Fernet 密文，明文回显。
func issueAPIToken(u *UserWithToken) {
	token := security.UUID4()
	u.APITokenHash = security.SHA256Hex(token)
	u.APITokenEnc = security.EncryptSecret(token)
	u.APIToken = &token
}

// echoAPIToken 读取路径解密回显（无令牌 / 解密失败为 nil）。
func echoAPIToken(u *UserWithToken) { u.APIToken = security.DecryptSecret(u.APITokenEnc) }

// EnsureSelfAPIToken 返回当前用户自己的接口令牌：从未生成过时创建一次，
// 首次打开「用户设置」即可复制 MCP 令牌。已有令牌只解密回显，不轮换。
func EnsureSelfAPIToken(s *db.Session, userID int64) (*UserWithToken, error) {
	u, err := getUser(s, userID)
	if err != nil {
		return nil, err
	}
	if u.APITokenHash != "" {
		return u, nil
	}
	issueAPIToken(u)
	// 首次生成令牌不改 version：这只是补齐凭证，不应让当前刷新令牌失效。
	u.UpdatedAt = common.UTCNow()
	if _, err := s.Exec("UPDATE app_user SET api_token_hash = ?, api_token_enc = ?, updated_at = ? WHERE id = ?",
		u.APITokenHash, u.APITokenEnc, u.UpdatedAt, u.ID); err != nil {
		return nil, err
	}
	return u, nil
}

// ChangeOwnPassword 修改当前用户密码：有登录态即可修改，不再校验旧密码。
// 版本号 +1 使旧刷新令牌失效（接口令牌不受影响）。
func ChangeOwnPassword(s *db.Session, userID int64, next string) error {
	u, err := getUser(s, userID)
	if err != nil {
		return err
	}
	prevVersion := u.Version
	u.PasswordHash = security.HashPassword(next)
	u.Version++
	u.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE app_user SET password_hash = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		u.PasswordHash, u.Version, u.UpdatedAt, u.ID, prevVersion)
	if err != nil {
		return err
	}
	return common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM app_user WHERE id = ?", u.ID)
}

func duplicateUsername() error {
	return apperr.New("DUPLICATE_USERNAME", "用户名已存在").WithStatus(409)
}

// permissionBits 权限键数组 → 位图；未知键返回 422 INVALID_PERMISSIONS。
// 写权限自动带上同模块读权限（由 domain.PermissionBits 归一化）。
func permissionBits(keys []string) (domain.Permission, error) {
	bits, unknown := domain.PermissionBits(keys)
	if len(unknown) > 0 {
		return 0, apperr.New("INVALID_PERMISSIONS", "包含未知的权限键").WithStatus(422).
			WithDetails(apperr.D{"permissions": unknown})
	}
	return bits, nil
}

// organizationNameMap 批量取组织名（用户列表避免 N+1）。
func organizationNameMap(s *db.Session, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	uniq := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		uniq = append(uniq, id)
	}
	if len(uniq) == 0 {
		return out, nil
	}
	var rows []model.Organization
	if err := s.SelectIn(&rows, "SELECT id, name FROM organization WHERE id IN (?)", uniq); err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].ID] = rows[i].Name
	}
	return out, nil
}

// ListUsers 对应 list_users：关键字匹配用户名 / 姓名 / 所属组织名称（含小程序来源用户），
// organizationID 非空时按组织归属过滤，按 id 分页。
func ListUsers(s *db.Session, keyword *string, organizationID *int64, page, pageSize int64) ([]UserWithToken, int64, error) {
	w := common.Where{}
	if keyword != nil && *keyword != "" {
		like := "%" + common.LikeEscape(*keyword) + "%"
		w.Add("(username LIKE ? ESCAPE '/' OR display_name LIKE ? ESCAPE '/' OR organization_id IN (SELECT id FROM organization WHERE name LIKE ? ESCAPE '/'))", like, like, like)
	}
	if organizationID != nil && *organizationID > 0 {
		w.Add("organization_id = ?", *organizationID)
	}
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*) FROM app_user"+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	var users []model.User
	args := append(append([]any{}, w.Args...), pageSize, common.Offset(page, pageSize))
	if err := s.Select(&users, "SELECT "+model.ColsUser+" FROM app_user"+w.SQL()+" ORDER BY id LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	out := make([]UserWithToken, len(users))
	ids := make([]int64, len(users))
	orgIDs := make([]int64, len(users))
	for i := range users {
		ids[i] = users[i].ID
		orgIDs[i] = users[i].OrganizationID
		out[i] = UserWithToken{User: users[i]}
		echoAPIToken(&out[i])
	}
	orgNames, err := organizationNameMap(s, orgIDs)
	if err != nil {
		return nil, 0, err
	}
	counts, err := thirdparty.CountByUserIDs(s, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		out[i].OrganizationName = orgNames[out[i].OrganizationID]
		out[i].ThirdPartyAccountCount = counts[out[i].ID]
	}
	return out, total, nil
}

func CreateUser(s *db.Session, data schema.UserCreate) (*UserWithToken, error) {
	// 未传 permissions 时使用高级设置里的默认用户权限；显式传空数组表示不授予任何权限。
	bits := domain.DefaultRegistrationPermissions
	var err error
	if data.Permissions != nil {
		if bits, err = permissionBits(*data.Permissions); err != nil {
			return nil, err
		}
	} else if bits, err = appsettings.GetDefaultPermissions(s); err != nil {
		return nil, err
	}
	// 未指定组织时落默认组织（高级设置里不维护默认组织，统一由组织架构的 is_default 决定）。
	var org *model.Organization
	if data.OrganizationID != nil {
		org, err = organization.Resolve(s, *data.OrganizationID)
	} else {
		org, err = organization.Default(s)
	}
	if err != nil {
		return nil, err
	}
	now := common.UTCNow()
	u := &UserWithToken{User: model.User{
		Username: data.Username, PasswordHash: security.HashPassword(data.Password), DisplayName: data.DisplayName,
		OrganizationID: org.ID, Permissions: int64(bits),
		CreatedAt: now, UpdatedAt: now, Version: 1,
	}, OrganizationName: org.Name}
	issueAPIToken(u)
	id, err := s.Insert("INSERT INTO app_user (username, password_hash, api_token_hash, api_token_enc, display_name, organization_id, permissions, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		u.Username, u.PasswordHash, u.APITokenHash, u.APITokenEnc, u.DisplayName,
		u.OrganizationID, u.Permissions, u.CreatedAt, u.UpdatedAt, u.Version)
	if err != nil {
		if db.IsIntegrity(err) {
			return nil, duplicateUsername()
		}
		return nil, err
	}
	u.ID = id
	if err := events.Publish(s, domain.EventUserCreated, map[string]any{
		"id": id, "username": u.Username, "display_name": u.DisplayName,
		"organization_id": u.OrganizationID, "organization_name": u.OrganizationName,
		"permissions": domain.Permission(u.Permissions).Keys(),
	}); err != nil {
		return nil, err
	}
	return u, nil
}

func getUser(s *db.Session, id int64) (*UserWithToken, error) {
	u, err := auth.GetUser(s, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.NotFound("用户")
	}
	out := &UserWithToken{User: *u}
	if org, err := organization.Get(s, u.OrganizationID); err != nil {
		return nil, err
	} else if org != nil {
		out.OrganizationName = org.Name
	}
	// 令牌回显约定：每次读取都解密回显明文令牌（加密入库、哈希认证查找）。
	echoAPIToken(out)
	return out, nil
}

// UserRead 把用户行转成带组织名的读模型（登录 / 刷新 / 当前用户等直接持有用户行的场景）。
func UserRead(s *db.Session, u *model.User) (schema.UserRead, error) {
	out := schema.NewUserRead(u)
	if org, err := organization.Get(s, u.OrganizationID); err != nil {
		return schema.UserRead{}, err
	} else if org != nil {
		out.OrganizationName = org.Name
	}
	return out, nil
}

func UpdateUser(s *db.Session, id int64, data schema.UserUpdate) (*UserWithToken, error) {
	u, err := getUser(s, id)
	if err != nil {
		return nil, err
	}
	if err := apperr.ValidateVersion(&data.Version, u.Version); err != nil {
		return nil, err
	}
	if data.Username != nil {
		u.Username = *data.Username
	}
	if data.DisplayName != nil {
		u.DisplayName = *data.DisplayName
	}
	if data.OrganizationID != nil {
		org, err := organization.Resolve(s, *data.OrganizationID)
		if err != nil {
			return nil, err
		}
		u.OrganizationID = org.ID
		u.OrganizationName = org.Name
	}
	if data.Password != nil && *data.Password != "" {
		u.PasswordHash = security.HashPassword(*data.Password)
	}
	if data.Permissions != nil {
		bits, err := permissionBits(*data.Permissions)
		if err != nil {
			return nil, err
		}
		u.Permissions = int64(bits)
	}
	prevVersion := u.Version
	u.Version++
	u.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE app_user SET username = ?, display_name = ?, organization_id = ?, password_hash = ?, permissions = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		u.Username, u.DisplayName, u.OrganizationID, u.PasswordHash, u.Permissions, u.Version, u.UpdatedAt, u.ID, prevVersion)
	if err != nil {
		if db.IsIntegrity(err) {
			return nil, duplicateUsername()
		}
		return nil, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM app_user WHERE id = ?", u.ID); err != nil {
		return nil, err
	}
	return getUser(s, id)
}

func RegenerateAPIToken(s *db.Session, id, version int64) (*UserWithToken, error) {
	u, err := getUser(s, id)
	if err != nil {
		return nil, err
	}
	if err := apperr.ValidateVersion(&version, u.Version); err != nil {
		return nil, err
	}
	issueAPIToken(u)
	prevVersion := u.Version
	u.Version++
	u.UpdatedAt = common.UTCNow()
	res, err := s.Exec("UPDATE app_user SET api_token_hash = ?, api_token_enc = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		u.APITokenHash, u.APITokenEnc, u.Version, u.UpdatedAt, u.ID, prevVersion)
	if err != nil {
		return nil, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM app_user WHERE id = ?", u.ID); err != nil {
		return nil, err
	}
	return getUser(s, id)
}

func DeleteUser(s *db.Session, id, currentUserID int64) error {
	u, err := getUser(s, id)
	if err != nil {
		return err
	}
	if u.ID == currentUserID {
		return apperr.New("CANNOT_DELETE_CURRENT_USER", "不能删除当前登录用户").WithStatus(409)
	}
	_, err = s.Exec("DELETE FROM app_user WHERE id = ?", u.ID)
	return err
}

// MergeUsers 把 source 账号并入 target 账号：目标保留姓名 / 部门（页面里选定哪个是目标），
// 来源账号的微信身份随迁，权限位按位或取并集，来源账号随后删除。
// 微信身份的 openid 唯一：两边都已绑定微信时保留目标的（来源微信号随后解绑）。
func MergeUsers(s *db.Session, targetID int64, data schema.UserMergeRequest) (*UserWithToken, error) {
	if targetID == data.SourceUserID {
		return nil, apperr.New("CANNOT_MERGE_SELF", "不能将账号合并到自身").WithStatus(400)
	}
	var rows []model.User
	if err := s.SelectIn(&rows, "SELECT "+model.ColsUser+" FROM app_user WHERE id IN (?) FOR UPDATE",
		[]int64{targetID, data.SourceUserID}); err != nil {
		return nil, err
	}
	byID := map[int64]model.User{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	t, okT := byID[targetID]
	so, okS := byID[data.SourceUserID]
	if !okT || !okS {
		return nil, apperr.NotFound("用户")
	}
	target, source := t, so
	if err := apperr.ValidateVersion(&data.TargetVersion, target.Version); err != nil {
		return nil, err
	}
	if err := apperr.ValidateVersion(&data.SourceVersion, source.Version); err != nil {
		return nil, err
	}

	now := common.UTCNow()
	// 权限位取并集（写权限自动带读权限在保存时已归一，这里再归一次防御历史数据）。
	target.Permissions = int64(domain.Permission(target.Permissions | source.Permissions).Normalize())
	// 最近使用时间保留较近的一次，避免活跃度信息丢失
	latest := target.LastUsedAt
	if source.LastUsedAt != nil && (latest == nil || source.LastUsedAt.After(*latest)) {
		t := *source.LastUsedAt
		latest = &t
	}
	target.LastUsedAt = latest
	targetPrevVersion := target.Version
	target.Version++
	target.UpdatedAt = now
	res, err := s.Exec("UPDATE app_user SET last_used_at = ?, permissions = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		target.LastUsedAt, target.Permissions, target.Version, target.UpdatedAt, target.ID, targetPrevVersion)
	if err != nil {
		return nil, err
	}
	if err := common.RequireVersionWrite(s, res, targetPrevVersion, "SELECT version FROM app_user WHERE id = ?", target.ID); err != nil {
		return nil, err
	}
	// 来源用户的全部三方账号转移到目标用户；user_id 不在账号唯一键里，不会产生冲突。
	if err := thirdparty.TransferByUser(s, source.ID, target.ID); err != nil {
		return nil, err
	}
	// 删除来源账号（业务数据引用以 409 提示）
	delRes, err := s.Exec("DELETE FROM app_user WHERE id = ? AND version = ?", source.ID, source.Version)
	if err != nil {
		if db.IsIntegrity(err) {
			return nil, apperr.New("USER_HAS_REFERENCES", "该账号存在业务数据引用（导出任务 / 分享链接 / 备忘录等），无法合并").WithStatus(409)
		}
		return nil, err
	}
	if err := common.RequireVersionWrite(s, delRes, source.Version, "SELECT version FROM app_user WHERE id = ?", source.ID); err != nil {
		return nil, err
	}
	if err := events.Publish(s, domain.EventUserMerged, map[string]any{
		"target_user_id": target.ID, "source_user_id": source.ID,
		"target_username": target.Username, "source_username": source.Username,
	}); err != nil {
		return nil, err
	}
	return getUser(s, target.ID)
}
