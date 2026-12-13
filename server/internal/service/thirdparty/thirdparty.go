// Package thirdparty 管理用户与三方账号（当前为微信小程序）的一对多关系。
// 登录按 provider + app_id + openid 反查用户；一个用户可绑定多个账号。
package thirdparty

import (
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// ProviderWechatMiniProgram 微信小程序 provider 标识。
const ProviderWechatMiniProgram = "wechat_miniprogram"

// Account 是账号 + 所属用户的展示结构。
type Account struct {
	model.ThirdPartyAccount
	Username        string
	UserDisplayName string
}

// Filter 管理端列表筛选。
type Filter struct {
	UserID   *int64
	Provider string
	AppID    string
	Keyword  string
	Page     int64
	PageSize int64
}

// FindByOpenID 按 provider + app_id + openid 查账号；兼容旧库 app_id 为空的记录并回填。
func FindByOpenID(s *db.Session, provider, appID, openid string) (*model.ThirdPartyAccount, error) {
	var row model.ThirdPartyAccount
	found, err := s.Find(&row, "SELECT "+model.ColsThirdPartyAccount+" FROM third_party_account WHERE provider = ? AND app_id = ? AND openid = ?",
		provider, appID, openid)
	if err != nil {
		return nil, err
	}
	if found {
		return &row, nil
	}
	if appID == "" {
		return nil, nil
	}
	found, err = s.Find(&row, "SELECT "+model.ColsThirdPartyAccount+" FROM third_party_account WHERE provider = ? AND app_id = '' AND openid = ?",
		provider, openid)
	if err != nil || !found {
		return nil, err
	}
	// 旧库迁移数据没有 app_id：登录成功后顺手补上，后续按精确键命中。
	if _, err := s.Exec("UPDATE third_party_account SET app_id = ?, updated_at = ? WHERE id = ?", appID, common.UTCNow(), row.ID); err != nil {
		return nil, err
	}
	row.AppID = appID
	return &row, nil
}

// FindByID 按主键查账号（不存在返回 nil）。
func FindByID(s *db.Session, id int64) (*model.ThirdPartyAccount, error) {
	var row model.ThirdPartyAccount
	ok, err := s.Find(&row, "SELECT "+model.ColsThirdPartyAccount+" FROM third_party_account WHERE id = ?", id)
	if err != nil || !ok {
		return nil, err
	}
	return &row, nil
}

// Touch 记录账号最近登录时间；不递增 version，避免把管理端编辑顶掉。
func Touch(s *db.Session, id int64, at jtype.UTCTime) error {
	_, err := s.Exec("UPDATE third_party_account SET last_used_at = ? WHERE id = ?", at, id)
	return err
}

// List 管理端分页查询；带所属用户名 / 显示名。
func List(s *db.Session, f Filter) ([]Account, int64, error) {
	w := common.Where{}
	if f.UserID != nil {
		w.Add("a.user_id = ?", *f.UserID)
	}
	if f.Provider != "" {
		w.Add("a.provider = ?", f.Provider)
	}
	if f.AppID != "" {
		w.Add("a.app_id = ?", f.AppID)
	}
	if keyword := strings.TrimSpace(f.Keyword); keyword != "" {
		like := "%" + common.LikeEscape(keyword) + "%"
		w.Add("(a.openid LIKE ? ESCAPE '/' OR a.display_name LIKE ? ESCAPE '/' OR u.username LIKE ? ESCAPE '/' OR u.display_name LIKE ? ESCAPE '/')",
			like, like, like, like)
	}
	const from = " FROM third_party_account a JOIN app_user u ON u.id = a.user_id"
	var total int64
	if err := s.Get(&total, "SELECT COUNT(*)"+from+w.SQL(), w.Args...); err != nil {
		return nil, 0, err
	}
	page, size := f.Page, f.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	args := append(append([]any{}, w.Args...), size, common.Offset(page, size))
	var rows []struct {
		model.ThirdPartyAccount
		Username        string `db:"username"`
		UserDisplayName string `db:"user_display_name"`
	}
	if err := s.Select(&rows, "SELECT a.id, a.user_id, a.provider, a.app_id, a.openid, a.unionid, a.display_name, a.last_used_at, a.created_at, a.updated_at, a.version, u.username, u.display_name AS user_display_name"+
		from+w.SQL()+" ORDER BY a.id DESC LIMIT ? OFFSET ?", args...); err != nil {
		return nil, 0, err
	}
	out := make([]Account, len(rows))
	for i := range rows {
		out[i] = Account{ThirdPartyAccount: rows[i].ThirdPartyAccount, Username: rows[i].Username, UserDisplayName: rows[i].UserDisplayName}
	}
	return out, total, nil
}

// Create 把已有账号绑定到用户；重复绑定返回冲突并带已有用户信息。
func Create(s *db.Session, data schema.ThirdPartyAccountCreate) (*Account, error) {
	appID := ""
	if data.AppID != nil {
		appID = strings.TrimSpace(*data.AppID)
	}
	provider := strings.TrimSpace(data.Provider)
	openid := strings.TrimSpace(data.OpenID)
	if provider == "" || openid == "" {
		return nil, apperr.New("VALIDATION_ERROR", "provider 与 openid 不能为空").WithStatus(422)
	}
	var user model.User
	ok, err := s.Find(&user, "SELECT "+model.ColsUser+" FROM app_user WHERE id = ?", data.UserID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.NotFound("用户")
	}
	if existing, err := FindByOpenID(s, provider, appID, openid); err != nil {
		return nil, err
	} else if existing != nil {
		return nil, apperr.New("THIRD_PARTY_ACCOUNT_ALREADY_BOUND", "该三方账号已绑定其他用户").WithStatus(409).
			WithDetails(apperr.D{"account_id": existing.ID, "user_id": existing.UserID})
	}
	now := common.UTCNow()
	display := ""
	if data.DisplayName != nil {
		display = strings.TrimSpace(*data.DisplayName)
	}
	id, err := s.Insert("INSERT INTO third_party_account (user_id, provider, app_id, openid, unionid, display_name, last_used_at, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, NULL, ?, ?, 1)",
		data.UserID, provider, appID, openid, data.UnionID, display, now, now)
	if err != nil {
		if db.IsIntegrity(err) {
			return nil, apperr.New("THIRD_PARTY_ACCOUNT_ALREADY_BOUND", "该三方账号已绑定其他用户").WithStatus(409)
		}
		return nil, err
	}
	acc := model.ThirdPartyAccount{ID: id, UserID: data.UserID, Provider: provider, AppID: appID, OpenID: openid,
		UnionID: data.UnionID, DisplayName: display, CreatedAt: now, UpdatedAt: now, Version: 1}
	return &Account{ThirdPartyAccount: acc, Username: user.Username, UserDisplayName: user.DisplayName}, nil
}

// Update 修改显示名 / 修正 app_id / 转移给另一个用户；openid 与 provider 不可改。
func Update(s *db.Session, id int64, data schema.ThirdPartyAccountUpdate) (*Account, error) {
	row, err := FindByID(s, id)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.NotFound("三方账号")
	}
	if err := apperr.ValidateVersion(&data.Version, row.Version); err != nil {
		return nil, err
	}
	if data.UserID != nil {
		var exists int
		ok, err := s.Find(&exists, "SELECT 1 FROM app_user WHERE id = ?", *data.UserID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, apperr.NotFound("用户")
		}
		row.UserID = *data.UserID
	}
	if data.AppID != nil {
		row.AppID = strings.TrimSpace(*data.AppID)
	}
	if data.UnionID != nil {
		row.UnionID = data.UnionID
	}
	if data.DisplayName != nil {
		row.DisplayName = strings.TrimSpace(*data.DisplayName)
	}
	row.Version++
	row.UpdatedAt = common.UTCNow()
	if _, err := s.Exec("UPDATE third_party_account SET user_id = ?, app_id = ?, unionid = ?, display_name = ?, version = ?, updated_at = ? WHERE id = ?",
		row.UserID, row.AppID, row.UnionID, row.DisplayName, row.Version, row.UpdatedAt, row.ID); err != nil {
		if db.IsIntegrity(err) {
			return nil, apperr.New("THIRD_PARTY_ACCOUNT_ALREADY_BOUND", "该三方账号已绑定其他用户").WithStatus(409)
		}
		return nil, err
	}
	acc, err := loadAccount(s, row.ID)
	if err != nil {
		return nil, err
	}
	return acc, nil
}

// Delete 解绑一个账号（硬删除；用户本身保留）。
func Delete(s *db.Session, id int64) error {
	row, err := FindByID(s, id)
	if err != nil {
		return err
	}
	if row == nil {
		return apperr.NotFound("三方账号")
	}
	_, err = s.Exec("DELETE FROM third_party_account WHERE id = ?", id)
	return err
}

// TransferByUser 把来源用户的全部三方账号转给目标用户（用户合并用）。
func TransferByUser(s *db.Session, sourceUserID, targetUserID int64) error {
	_, err := s.Exec("UPDATE third_party_account SET user_id = ?, updated_at = ? WHERE user_id = ?",
		targetUserID, common.UTCNow(), sourceUserID)
	return err
}

// CountByUserIDs 批量统计每个用户的三方账号数量。
func CountByUserIDs(s *db.Session, userIDs []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID int64 `db:"user_id"`
		Total  int64 `db:"total"`
	}
	if err := s.SelectIn(&rows, "SELECT user_id, COUNT(*) AS total FROM third_party_account WHERE user_id IN (?) GROUP BY user_id", userIDs); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.UserID] = r.Total
	}
	return out, nil
}

// FirstOpenIDByUserIDs 取每个用户最早绑定的微信 openid（过渡期回显 wechat_openid）。
func FirstOpenIDByUserIDs(s *db.Session, userIDs []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID int64  `db:"user_id"`
		OpenID string `db:"openid"`
	}
	if err := s.SelectIn(&rows, "SELECT DISTINCT ON (user_id) user_id, openid FROM third_party_account WHERE user_id IN (?) AND provider = ? ORDER BY user_id, id", userIDs, ProviderWechatMiniProgram); err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.UserID] = r.OpenID
	}
	return out, nil
}

func loadAccount(s *db.Session, id int64) (*Account, error) {
	var row struct {
		model.ThirdPartyAccount
		Username        string `db:"username"`
		UserDisplayName string `db:"user_display_name"`
	}
	ok, err := s.Find(&row, "SELECT a.id, a.user_id, a.provider, a.app_id, a.openid, a.unionid, a.display_name, a.last_used_at, a.created_at, a.updated_at, a.version, u.username, u.display_name AS user_display_name FROM third_party_account a JOIN app_user u ON u.id = a.user_id WHERE a.id = ?", id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return &Account{ThirdPartyAccount: row.ThirdPartyAccount, Username: row.Username, UserDisplayName: row.UserDisplayName}, nil
}

// Read 转接口结构。
func Read(a *Account) schema.ThirdPartyAccountRead {
	var lastUsed *jtype.UTCTime
	if a.LastUsedAt != nil {
		lastUsed = ptr(jtype.NewUTC(*a.LastUsedAt))
	}
	return schema.ThirdPartyAccountRead{
		ID: a.ID, UserID: a.UserID, Username: a.Username, UserDisplayName: a.UserDisplayName,
		Provider: a.Provider, AppID: a.AppID, OpenID: a.OpenID, UnionID: a.UnionID,
		DisplayName: a.DisplayName, LastUsedAt: lastUsed,
		CreatedAt: jtype.NewUTC(a.CreatedAt), UpdatedAt: jtype.NewUTC(a.UpdatedAt), Version: a.Version,
	}
}

func ptr(t jtype.UTCTime) *jtype.UTCTime { return &t }
