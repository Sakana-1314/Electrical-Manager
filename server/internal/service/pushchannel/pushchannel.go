// Package pushchannel 管理端自定义推送渠道：加密保存 WebHook URL / Secret，读取时解密回显。
package pushchannel

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/domain"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/jtype"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/security"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

// List 全部渠道（管理端）。
func List(s *db.Session) ([]schema.PushChannelRead, error) {
	var rows []model.PushChannel
	if err := s.Select(&rows, "SELECT "+model.ColsPushChannel+" FROM push_channel ORDER BY id"); err != nil {
		return nil, err
	}
	out := make([]schema.PushChannelRead, len(rows))
	for i := range rows {
		out[i] = Read(&rows[i])
	}
	return out, nil
}

// Create 新建渠道。
func Create(s *db.Session, data schema.PushChannelCreate) (schema.PushChannelRead, error) {
	events, err := normalizeEvents(data.Events)
	if err != nil {
		return schema.PushChannelRead{}, err
	}
	if err := validateURL(data.WebhookURL); err != nil {
		return schema.PushChannelRead{}, err
	}
	enabled := true
	if data.Enabled != nil {
		enabled = *data.Enabled
	}
	now := common.UTCNow()
	row := model.PushChannel{
		Name:          strings.TrimSpace(data.Name),
		Platform:      domain.WebhookPlatform.ToDB(data.Platform),
		WebhookURLEnc: security.EncryptSecret(strings.TrimSpace(data.WebhookURL)),
		SecretEnc:     encryptOptional(data.Secret),
		Enabled:       enabled,
		Events:        eventsJSON(events),
		CreatedAt:     now,
		UpdatedAt:     now,
		Version:       1,
	}
	id, err := s.Insert(
		"INSERT INTO push_channel (name, platform, webhook_url_enc, secret_enc, enabled, events, created_at, updated_at, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		row.Name, row.Platform, row.WebhookURLEnc, row.SecretEnc, row.Enabled, row.Events, row.CreatedAt, row.UpdatedAt, row.Version,
	)
	if err != nil {
		if db.IsDuplicate(err) {
			return schema.PushChannelRead{}, apperr.New("DUPLICATE_PUSH_CHANNEL", "渠道名称已存在").WithStatus(409)
		}
		return schema.PushChannelRead{}, err
	}
	row.ID = id
	return Read(&row), nil
}

// Update 编辑渠道（version 乐观锁）。
func Update(s *db.Session, id int64, data schema.PushChannelUpdate) (schema.PushChannelRead, error) {
	row, err := get(s, id)
	if err != nil {
		return schema.PushChannelRead{}, err
	}
	if err := apperr.ValidateVersion(&data.Version, row.Version); err != nil {
		return schema.PushChannelRead{}, err
	}
	if data.Name != nil {
		if strings.TrimSpace(*data.Name) == "" {
			return schema.PushChannelRead{}, invalid("渠道名称不能为空")
		}
		row.Name = strings.TrimSpace(*data.Name)
	}
	if data.Platform != nil {
		row.Platform = domain.WebhookPlatform.ToDB(*data.Platform)
	}
	if data.WebhookURL != nil {
		if err := validateURL(*data.WebhookURL); err != nil {
			return schema.PushChannelRead{}, err
		}
		row.WebhookURLEnc = security.EncryptSecret(strings.TrimSpace(*data.WebhookURL))
	}
	if data.Secret != nil {
		row.SecretEnc = encryptOptional(data.Secret)
	}
	if data.Enabled != nil {
		row.Enabled = *data.Enabled
	}
	if data.Events != nil {
		events, err := normalizeEvents(*data.Events)
		if err != nil {
			return schema.PushChannelRead{}, err
		}
		row.Events = eventsJSON(events)
	}
	prevVersion := row.Version
	row.Version++
	row.UpdatedAt = common.UTCNow()
	res, err := s.Exec(
		"UPDATE push_channel SET name = ?, platform = ?, webhook_url_enc = ?, secret_enc = ?, enabled = ?, events = ?, version = ?, updated_at = ? WHERE id = ? AND version = ?",
		row.Name, row.Platform, row.WebhookURLEnc, row.SecretEnc, row.Enabled, row.Events, row.Version, row.UpdatedAt, row.ID, prevVersion,
	)
	if err != nil {
		if db.IsDuplicate(err) {
			return schema.PushChannelRead{}, apperr.New("DUPLICATE_PUSH_CHANNEL", "渠道名称已存在").WithStatus(409)
		}
		return schema.PushChannelRead{}, err
	}
	if err := common.RequireVersionWrite(s, res, prevVersion, "SELECT version FROM push_channel WHERE id = ?", row.ID); err != nil {
		return schema.PushChannelRead{}, err
	}
	return Read(row), nil
}

// Delete 删除渠道（未完成的投递随外键级联删除）。
func Delete(s *db.Session, id int64) error {
	if _, err := get(s, id); err != nil {
		return err
	}
	_, err := s.Exec("DELETE FROM push_channel WHERE id = ?", id)
	return err
}

// Get 读取渠道（管理端测试发送用）。
func Get(s *db.Session, id int64) (schema.PushChannelRead, error) {
	row, err := get(s, id)
	if err != nil {
		return schema.PushChannelRead{}, err
	}
	return Read(row), nil
}

// GetCredentials 投递时读取解密后的 URL / Secret。
func GetCredentials(s *db.Session, id int64) (string, string, error) {
	row, err := get(s, id)
	if err != nil {
		return "", "", err
	}
	url := security.DecryptSecret(row.WebhookURLEnc)
	secret := security.DecryptSecret(row.SecretEnc)
	if url == nil {
		return "", "", apperr.New("INVALID_PUSH_CREDENTIALS", "推送渠道凭证无法解密").WithStatus(500)
	}
	outSecret := ""
	if secret != nil {
		outSecret = *secret
	}
	return *url, outSecret, nil
}

// EventOptions 管理端可勾选的事件目录。
func EventOptions() schema.PushEventsRead {
	out := make([]schema.PushEventRead, len(domain.EventCatalog))
	for i, def := range domain.EventCatalog {
		out[i] = schema.PushEventRead{Key: def.Key, Label: def.Label, Module: def.Module, Description: def.Description}
	}
	return schema.PushEventsRead{Events: out}
}

// Read 解密回显渠道（列表 / 编辑 / 测试都用同一份读模型）。
func Read(row *model.PushChannel) schema.PushChannelRead {
	urlValue, secret := "", ""
	if v := security.DecryptSecret(row.WebhookURLEnc); v != nil {
		urlValue = *v
	}
	if v := security.DecryptSecret(row.SecretEnc); v != nil {
		secret = *v
	}
	events := []string{}
	_ = json.Unmarshal(row.Events, &events)
	if events == nil {
		events = []string{}
	}
	return schema.PushChannelRead{
		ID: row.ID, Name: row.Name, Platform: domain.WebhookPlatform.FromDB(row.Platform),
		WebhookURL: urlValue, Secret: secret, Enabled: row.Enabled, Events: events,
		CreatedAt: jtype.NewUTC(row.CreatedAt), UpdatedAt: jtype.NewUTC(row.UpdatedAt), Version: row.Version,
	}
}

func get(s *db.Session, id int64) (*model.PushChannel, error) {
	var row model.PushChannel
	ok, err := s.Find(&row, "SELECT "+model.ColsPushChannel+" FROM push_channel WHERE id = ?", id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperr.NotFound("推送渠道")
	}
	return &row, nil
}

func normalizeEvents(events []string) ([]string, error) {
	out := make([]string, 0, len(events))
	seen := map[string]bool{}
	for _, eventType := range events {
		if _, ok := domain.EventDefinitionByKey(eventType); !ok {
			return nil, invalid("未知的推送事件：" + eventType)
		}
		if !seen[eventType] {
			seen[eventType] = true
			out = append(out, eventType)
		}
	}
	return out, nil
}

func eventsJSON(events []string) jtype.JSON {
	raw, _ := json.Marshal(events)
	return jtype.JSON(raw)
}

func encryptOptional(value *string) string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return ""
	}
	return security.EncryptSecret(strings.TrimSpace(*value))
}

func validateURL(value string) error {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return invalid("WebHook URL 必须是 http(s) 地址")
	}
	return nil
}

func invalid(message string) error {
	return apperr.New("VALIDATION_ERROR", message).WithStatus(422)
}
