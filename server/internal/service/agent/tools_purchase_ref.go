package agent

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/schema"
)

// 工具面向大模型，不返回数据库内部 id：每条申购计划 / 申购记录带一个服务端签发的限时引用 ref。
// ref 的载荷包含实体类型、内部 id、所属项目与过期时间，并用从 APP_JWT_SECRET 派生的密钥做 HMAC 签名：
//   - 模型原样传回即可精确定位同一条记录，避免按名称 / 型号等业务条件匹配产生歧义或误改；
//   - 模型篡改任意字符、跨项目或跨类型使用都会返回 REF_INVALID；
//   - 过期后返回 REF_EXPIRED，模型重新查询即可拿到新的 ref（有效期 30 分钟）。

const (
	refKindPlan             = "plan"
	refKindRecord           = "record"
	refTTL                  = 30 * time.Minute
	ambiguityCandidateLimit = 6
	refDesc                 = "限时签名引用，来自查询或详情结果；原样传回，不要修改，约 30 分钟有效。"
	versionDesc             = "最新乐观锁版本号，来自最近一次查询或详情结果。"
	imageRefDesc            = "图片的限时签名引用，来自台账详情；原样传回，不要修改。"
	suggestedNextDesc       = "推荐的下一步工具调用（含工具名、原因与建议参数）。"
)

// refPayload 是签名引用的载荷；字段名尽量短以控制模型上下文里的 token 长度。
type refPayload struct {
	Kind      string `json:"k"`
	ID        int64  `json:"i"`
	ProjectID int64  `json:"p"`
	ExpiresAt int64  `json:"e"`
}

func refSigningKey() []byte {
	mac := hmac.New(sha256.New, []byte(config.S.JWTSecret))
	mac.Write([]byte("electrical-manager:agent-ref:v1"))
	return mac.Sum(nil)
}

func encodeRefAt(kind string, id, projectID int64, now time.Time) string {
	raw, _ := json.Marshal(refPayload{
		Kind: kind, ID: id, ProjectID: projectID, ExpiresAt: now.Add(refTTL).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, refSigningKey())
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func encodePlanRef(id, projectID int64) string {
	return encodeRefAt(refKindPlan, id, projectID, time.Now())
}

func encodeRecordRef(id, projectID int64) string {
	return encodeRefAt(refKindRecord, id, projectID, time.Now())
}

func refError(code, message, nextTool string, nextArgs map[string]any) *ToolError {
	return toolErrorWithNext(code, message, nil,
		nextAction(nextTool, "重新查询目标并获取最新的 ref", nextArgs))
}

func decodeRefAt(token, kind string, projectID int64, now time.Time, nextTool string, nextArgs map[string]any) (int64, *ToolError) {
	invalid := func() (int64, *ToolError) {
		return 0, refError("REF_INVALID",
			"ref 无效（可能被修改、类型不匹配或不属于当前项目），请重新查询获取最新的 ref",
			nextTool, nextArgs)
	}
	token = strings.TrimSpace(token)
	payloadPart, sigPart, ok := strings.Cut(token, ".")
	if !ok || payloadPart == "" || sigPart == "" || strings.Contains(sigPart, ".") {
		return invalid()
	}
	gotSig, err := base64.RawURLEncoding.DecodeString(sigPart)
	if err != nil {
		return invalid()
	}
	mac := hmac.New(sha256.New, refSigningKey())
	mac.Write([]byte(payloadPart))
	if !hmac.Equal(gotSig, mac.Sum(nil)) {
		return invalid()
	}
	raw, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return invalid()
	}
	var payload refPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return invalid()
	}
	if payload.Kind != kind || payload.ID <= 0 || payload.ProjectID != projectID || payload.ExpiresAt <= 0 {
		return invalid()
	}
	if now.Unix() >= payload.ExpiresAt {
		return 0, refError("REF_EXPIRED", "ref 已过期，请重新查询获取最新的 ref", nextTool, nextArgs)
	}
	return payload.ID, nil
}

func decodePlanRef(token string, caller Caller) (int64, *ToolError) {
	return decodePlanRefAt(token, caller, time.Now())
}

func decodePlanRefAt(token string, caller Caller, now time.Time) (int64, *ToolError) {
	return decodeRefAt(token, refKindPlan, caller.ProjectID, now,
		"purchase_search_plans", map[string]any{"bucket": "all"})
}

func decodeRecordRef(token string, caller Caller) (int64, *ToolError) {
	return decodeRecordRefAt(token, caller, time.Now())
}

func decodeRecordRefAt(token string, caller Caller, now time.Time) (int64, *ToolError) {
	return decodeRefAt(token, refKindRecord, caller.ProjectID, now,
		"purchase_search_records", nil)
}

func planTitle(r schema.PurchaseMaterialRead) string {
	name := "「" + strings.TrimSpace(r.Name) + "」"
	if spec := strings.TrimSpace(r.ModelSpec); spec != "" {
		return name + "（型号 " + spec + "）"
	}
	return name
}

func recordTitle(r schema.PurchaseRecordRead) string {
	name := "「" + strings.TrimSpace(r.MaterialName) + "」"
	parts := []string{}
	if spec := strings.TrimSpace(r.ModelSpec); spec != "" {
		parts = append(parts, "型号 "+spec)
	}
	if r.PurchaseOrderNo != nil && strings.TrimSpace(*r.PurchaseOrderNo) != "" {
		parts = append(parts, "采购单号 "+strings.TrimSpace(*r.PurchaseOrderNo))
	}
	if len(parts) > 0 {
		return name + "（" + strings.Join(parts, "，") + "）"
	}
	return name
}

func versionConflictError(tool string, currentVersion int64, refKey, ref string) *ToolError {
	nextTool := "purchase_get_plan"
	if tool == "purchase_update_record" {
		nextTool = "purchase_get_record"
	}
	return toolErrorWithNext("VERSION_CONFLICT", "数据已被其他用户修改，请先查看最新内容后重试",
		map[string]any{"current_version": currentVersion, refKey: ref},
		nextAction(nextTool, "重新查看最新内容与 version 后再决定是否重试", map[string]any{refKey: ref}))
}

func anyOfRequired(props map[string]any, keys ...string) map[string]any {
	schema := jsonSchemaObject(props)
	options := make([]any, len(keys))
	for i, key := range keys {
		options[i] = map[string]any{"required": []any{key}}
	}
	schema["anyOf"] = options
	return schema
}
