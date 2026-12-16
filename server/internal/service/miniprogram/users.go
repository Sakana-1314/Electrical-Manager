package miniprogram

import (
	"crypto/md5"
	"encoding/hex"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/auth"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/events"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/organization"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/thirdparty"
)

// User 是统一用户在小程序端的读取结构；三方身份在 third_party_account，
// app_user.wechat_openid 仅作为过渡期兼容字段。
type User struct {
	model.User
}

func registrationDisabled() error {
	return apperr.New("MINI_PROGRAM_REGISTRATION_DISABLED", "当前暂未开放新用户绑定，请联系管理员").WithStatus(403)
}

// UserRead 对应 MiniProgramUserRead.model_validate(user)：permissions（权限位展开的键）供小程序端门禁，
// organization_id / organization_name 供个人信息展示与报修表单默认报修单位。
func UserRead(s *db.Session, u *User) schema.MiniProgramUserRead {
	organizationName := ""
	if org, err := organization.Get(s, u.OrganizationID); err == nil && org != nil {
		organizationName = org.Name
	}
	return schema.MiniProgramUserRead{
		ID: u.ID, DisplayName: u.DisplayName,
		OrganizationID: u.OrganizationID, OrganizationName: organizationName,
		WechatOpenid: u.WechatOpenid, Permissions: domain.Permission(u.Permissions).Normalize().Keys(),
		LastUsedAt: common.UTCPtr(u.LastUsedAt),
		CreatedAt:  jtype.NewUTC(u.CreatedAt), UpdatedAt: jtype.NewUTC(u.UpdatedAt), Version: u.Version,
	}
}

// getUser 对应 session.get(User, id)；不存在返回 nil。
func getUser(s *db.Session, id int64, forUpdate bool) (*User, error) {
	q := "SELECT " + model.ColsUser + " FROM app_user WHERE id = ?"
	if forUpdate {
		q += " FOR UPDATE"
	}
	var m model.User
	ok, err := s.Find(&m, q, id)
	if err != nil || !ok {
		return nil, err
	}
	return &User{User: m}, nil
}

// GetUser 按 id 读取小程序用户，不存在返回 nil。
func GetUser(s *db.Session, id int64) (*User, error) { return getUser(s, id, false) }

// LoadUser 为已鉴权的小程序用户构造读取结构（/me 等接口用）。
func LoadUser(s *db.Session, m *model.User) (*User, error) {
	return &User{User: *m}, nil
}

// findUserByOpenid 按微信 openid 查用户（单小程序，openid 直接落在 app_user 表），不存在返回 nil。
func findUserByOpenid(s *db.Session, openid string) (*User, error) {
	var m model.User
	ok, err := s.Find(&m, "SELECT "+model.ColsUser+" FROM app_user WHERE wechat_openid = ? LIMIT 1", openid)
	if err != nil || !ok {
		return nil, err
	}
	return &User{User: m}, nil
}

// miniProgramUsername 由 provider + appID + openid 派生唯一用户名（openid 本身可含特殊字符，这里哈希定长化）。
func miniProgramUsername(appID, openid string) string {
	sum := md5.Sum([]byte(thirdparty.ProviderWechatMiniProgram + "|" + appID + "|" + openid))
	return "wx_" + hex.EncodeToString(sum[:8])
}

// LoginWithWechat 对应 login_with_wechat：换取 openid 后查找已绑定用户。
// 返回 (用户或 nil, 实际 AppID, openid)；用户为 nil 表示需要补充个人信息。
func LoginWithWechat(s *db.Session, code string, appID *string) (*User, string, string, error) {
	requested := ""
	if appID != nil {
		requested = *appID
	}
	effectiveAppID, openid, err := ExchangeWechatCode(s.Ctx(), code, requested)
	if err != nil {
		return nil, "", "", err
	}
	var user *User
	account, err := thirdparty.FindByOpenID(s, thirdparty.ProviderWechatMiniProgram, effectiveAppID, openid)
	if err != nil {
		return nil, "", "", err
	}
	if account != nil {
		if user, err = getUser(s, account.UserID, false); err != nil {
			return nil, "", "", err
		}
		if user != nil {
			if err := thirdparty.Touch(s, account.ID, jtype.NewUTC(common.UTCNow())); err != nil {
				return nil, "", "", err
			}
		}
	}
	// 过渡期兼容：旧库只有 app_user.wechat_openid 时，登录后补一条三方账号。
	if user == nil {
		if user, err = findUserByOpenid(s, openid); err != nil {
			return nil, "", "", err
		}
		if user != nil {
			if _, err := thirdparty.Create(s, schema.ThirdPartyAccountCreate{
				UserID: user.ID, Provider: thirdparty.ProviderWechatMiniProgram, AppID: &effectiveAppID, OpenID: openid,
			}); err != nil {
				return nil, "", "", err
			}
		}
	}
	if user == nil {
		enabled, err := appsettings.IsMiniProgramRegistrationEnabled(s)
		if err != nil {
			return nil, "", "", err
		}
		if !enabled {
			return nil, "", "", registrationDisabled()
		}
	}
	if user != nil {
		if err := auth.MarkLastUsed(s, &user.User); err != nil {
			return nil, "", "", err
		}
	}
	return user, effectiveAppID, openid, nil
}

// RegisterUser 对应 register_user：按注册凭证里的 openid 建统一用户档案，
// 默认权限位 = 高级设置里的默认用户权限（能做什么由权限位决定）。
// 所属组织取请求指定的组织节点，未指定时落组织架构的默认组织；已存在时按一次登录处理且不覆盖姓名 / 组织。
func RegisterUser(s *db.Session, appID, openid, displayName string, organizationID *int64) (*User, error) {
	if account, err := thirdparty.FindByOpenID(s, thirdparty.ProviderWechatMiniProgram, appID, openid); err != nil {
		return nil, err
	} else if account != nil {
		u, err := getUser(s, account.UserID, false)
		if err != nil {
			return nil, err
		}
		if u != nil {
			if err := auth.MarkLastUsed(s, &u.User); err != nil {
				return nil, err
			}
			return u, nil
		}
	}
	// 过渡期兼容：旧库只有 app_user.wechat_openid 时，按一次登录处理并补建账号。
	existing, err := findUserByOpenid(s, openid)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if _, err := thirdparty.Create(s, schema.ThirdPartyAccountCreate{
			UserID: existing.ID, Provider: thirdparty.ProviderWechatMiniProgram, AppID: &appID, OpenID: openid,
		}); err != nil {
			return nil, err
		}
		if err := auth.MarkLastUsed(s, &existing.User); err != nil {
			return nil, err
		}
		return existing, nil
	}
	registrationEnabled, err := appsettings.IsMiniProgramRegistrationEnabled(s)
	if err != nil {
		return nil, err
	}
	if !registrationEnabled {
		return nil, registrationDisabled()
	}
	defaultPermissions, err := appsettings.GetDefaultPermissions(s)
	if err != nil {
		return nil, err
	}
	// 所属组织：指定了组织节点就校验并采用，否则落组织架构的默认组织（一级组织「游客」）。
	var org *model.Organization
	if organizationID != nil {
		org, err = organization.Resolve(s, *organizationID)
	} else {
		org, err = organization.Default(s)
	}
	if err != nil {
		return nil, err
	}
	now := common.UTCNow()
	user := &User{User: model.User{
		Username: miniProgramUsername(appID, openid), PasswordHash: "", APITokenHash: "", APITokenEnc: "",
		DisplayName: displayName, OrganizationID: org.ID,
		WechatOpenid: &openid, Permissions: int64(defaultPermissions),
		LastUsedAt: &now, CreatedAt: now, UpdatedAt: now, Version: 1,
	}}
	conflict := func(err error) error {
		if db.IsIntegrity(err) {
			return apperr.New("WECHAT_USER_CREATE_CONFLICT", "微信用户创建冲突，请重新登录").WithStatus(409)
		}
		return err
	}
	id, err := s.Insert("INSERT INTO app_user (username, password_hash, api_token_hash, api_token_enc, display_name, organization_id, wechat_openid, permissions, last_used_at, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		user.Username, user.PasswordHash, user.APITokenHash, user.APITokenEnc, user.DisplayName,
		user.OrganizationID, user.WechatOpenid, user.Permissions, user.LastUsedAt, user.CreatedAt, user.UpdatedAt, user.Version)
	if err != nil {
		return nil, conflict(err)
	}
	user.ID = id
	if _, err := thirdparty.Create(s, schema.ThirdPartyAccountCreate{
		UserID: id, Provider: thirdparty.ProviderWechatMiniProgram, AppID: &appID, OpenID: openid,
	}); err != nil {
		return nil, err
	}
	if err := events.Publish(s.System(), domain.EventMiniProgramUserBound, "app_user", user.ID, map[string]any{
		"display_name":      user.DisplayName,
		"organization_id":   user.OrganizationID,
		"organization_name": org.Name,
		"app_id":            appID,
		"permissions":       domain.Permission(user.Permissions).Keys(),
		"bound_at":          user.CreatedAt.Format(time.DateOnly+"T15:04:05") + "Z",
	}); err != nil {
		return nil, err
	}
	return user, nil
}
