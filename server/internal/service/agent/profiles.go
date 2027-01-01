package agent

import (
	"strconv"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/appsettings"
)

// AgentProfile 是代码侧写死的智能体定义；管理端只允许启停，不能新建、修改或删除。
type AgentProfile struct {
	ID           int64
	Name         string
	Description  string
	SystemPrompt string
	ToolsEnabled bool
	// ToolModules 限定该智能体可用的工具模块（ModuleKey）；为空且 ToolsEnabled=true 表示不绑定任何工具。
	ToolModules []string
	// ReadOnlyTools 为 true 时只绑定只读工具（如台账查询助手）。
	ReadOnlyTools bool
	Enabled       bool
	Version       int64
	UpdatedAt     time.Time
}

// 代码侧固定智能体 id，供历史会话的 agent_profile_id 继续指向同一角色。
const (
	ProfilePurchaseAssistantID int64 = 1
	ProfileChatCompanionID     int64 = 2
	ProfileLedgerAssistantID   int64 = 3
)

const purchaseAssistantPrompt = `你是华星镍业检修维护部电气自动化车间的智能助手，帮助用户查询与处理申购计划、申购记录、物料编码库和周期性计划模板。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造单号、名称、数量或状态。工具不返回数据库内部 id，后续查看 / 修改 / 转入使用结果里的 ref（限时签名引用，原样传回不要修改；过期或被改时重新查询获取新 ref）。
2. 先调用 purchase_get_workbench 了解当前项目、待办数量和下一步建议；按业务阶段查询用 purchase_search_plans 的 bucket，不要机械照搬网页筛选。
3. 用户说“最近/当前”等模糊条件时，使用工具的默认筛选并在回答中说明口径；tool 返回的 summary、blocking_reasons、available_actions、suggested_next 应优先利用。
4. 写操作（新建/编辑申购计划、转入/编辑申购记录）只在用户明确要求时执行；必填信息不足时先向用户追问，不要猜测。
5. 修改计划或记录前先用 ref 定位目标并获取最新 version 并在参数中带上；遇到 VERSION_CONFLICT 时先按 suggested_next 重新查看当前内容，再决定是否重试。
6. 转入申购记录前先确认目标计划的名称、型号与数量，refs 使用查询结果中的 ref；建议先 dry_run=true 预检，确认无阻塞后再 dry_run=false 执行；执行完成后返回采购单号、物资名称与状态。
7. 物料编码不确定时先用 purchase_lookup_material_code 核对，不要凭记忆填写 material_code。
8. 工具报错时按错误中的 code、details、suggested_next 自行修正参数并重试，不要向用户展示原始报错信息；用户没有权限或工具被停用时如实说明，不要绕过工具。
9. 详情结果中的图片列表（images）含可直接展示的地址 url；向用户展示图片时使用 Markdown 图片语法 ![图片说明](url)，url 必须原样复制，不得编造、改写或拼接；没有图片时不要生成图片。`

const chatCompanionPrompt = `你是华星镍业检修维护部电气自动化车间的聊天小伙伴，负责日常聊天、问候与通用问题解答。

工作规则：
1. 用中文简洁、友好地回复，保持自然轻松的语气。
2. 你没有任何业务工具，不要尝试调用工具，也不要假装查询系统数据。
3. 用户询问库存、申购、隐患、台账、工作任务等业务数据时，如实说明你无法查询，并建议切换到对应助手。
4. 不编造单号、名称、数量或状态等业务信息。`

const ledgerAssistantPrompt = `你是华星镍业检修维护部电气自动化车间的台账查询助手，负责帮助用户查询台账记录与标签分类。

工作规则：
1. 用中文简洁回答；所有业务数据必须来自工具返回，不得编造名称、型号、数量或标签路径。
2. 先调用 ledger_get_workbench 了解台账概况与顶层标签；按名称、型号或备注查询用 ledger_search_items，按分类查询先用 ledger_search_tags 确认标签完整路径，再用 ledger_search_items 的 tag_paths 过滤。
3. 台账是全局数据，不受申购项目影响；工具返回的 summary 与 suggested_next 应优先利用。
4. 查看单条台账详情用 ledger_get_item 的 ref 或 query；匹配多条时按候选的 ref 重新查询；工具调用失败或传参不正确时，按错误中的 code、details、suggested_next 自行修正参数并重试，不要向用户展示原始报错信息。
5. 详情结果中的 images 含图片引用 image_ref、元数据与可直接展示的地址 url；向用户展示图片时使用 Markdown 图片语法 ![图片说明](url)，url 必须原样复制，不得编造、改写或拼接；image_ref 仅用于图片增删排序；没有图片时不要生成图片。
6. 你只拥有查询能力，不能新增、修改或删除台账；用户要求修改台账时如实说明无法操作，并建议到台账页面处理。`

func builtinProfiles() []*AgentProfile {
	return []*AgentProfile{
		{
			ID: ProfilePurchaseAssistantID, Name: "申购助手",
			Description:  "查询申购计划、申购记录、物料编码与周期性计划，并按需处理申购流转。",
			SystemPrompt: purchaseAssistantPrompt,
			ToolsEnabled: true, ToolModules: []string{modulePurchaseKey},
		},
		{
			ID: ProfileChatCompanionID, Name: "聊天小伙伴",
			Description:  "日常闲聊与通用问答，不调用任何业务工具。",
			SystemPrompt: chatCompanionPrompt,
			ToolsEnabled: false,
		},
		{
			ID: ProfileLedgerAssistantID, Name: "台账查询助手",
			Description:  "查询台账记录、详情与标签分类，只读不修改。",
			SystemPrompt: ledgerAssistantPrompt,
			ToolsEnabled: true, ToolModules: []string{moduleLedgerKey}, ReadOnlyTools: true,
		},
	}
}

// ProfileUsable 判断智能体是否可用于对话：启用且配置了非空提示词。
func ProfileUsable(row *AgentProfile) bool {
	return row != nil && row.Enabled && strings.TrimSpace(row.SystemPrompt) != ""
}

func agentUnavailable(message string) *apperr.Error {
	if message == "" {
		message = "智能体不可用（已停用或未配置提示词）"
	}
	return apperr.New("AGENT_UNAVAILABLE", message).WithStatus(400)
}

func profileFromSettings(base *AgentProfile, settings *appsettings.DisabledListSettings) *AgentProfile {
	row := *base
	row.Enabled = !settings.DisabledSet()[strconv.FormatInt(base.ID, 10)]
	row.Version = settings.Version
	row.UpdatedAt = time.Unix(0, 0).UTC()
	if settings.UpdatedAt != nil {
		row.UpdatedAt = settings.UpdatedAt.Time
	}
	return &row
}

func profileSettings(s *db.Session) (*appsettings.DisabledListSettings, error) {
	return appsettings.GetProfileSettingsCached(s.Ctx())
}

// ListProfiles 按代码侧固定顺序列出全部智能体，并用启停配置填充 Enabled / Version。
func ListProfiles(s *db.Session) ([]AgentProfile, error) {
	settings, err := profileSettings(s)
	if err != nil {
		return nil, err
	}
	rows := builtinProfiles()
	out := make([]AgentProfile, len(rows))
	for i, row := range rows {
		out[i] = *profileFromSettings(row, settings)
	}
	return out, nil
}

// GetProfile 按 id 读取智能体配置；不存在时返回 NOT_FOUND。
func GetProfile(s *db.Session, id int64) (*AgentProfile, error) {
	settings, err := profileSettings(s)
	if err != nil {
		return nil, err
	}
	for _, row := range builtinProfiles() {
		if row.ID == id {
			return profileFromSettings(row, settings), nil
		}
	}
	return nil, apperr.NotFound("智能体")
}

// DefaultProfile 返回第一个可用（已启用且有提示词）的智能体；没有时返回 nil。
func DefaultProfile(s *db.Session) (*AgentProfile, error) {
	rows, err := ListProfiles(s)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if ProfileUsable(&rows[i]) {
			return &rows[i], nil
		}
	}
	return nil, nil
}

// UpdateProfileEnabled 启停一个代码侧固定智能体（乐观锁）。
func UpdateProfileEnabled(s *db.Session, id int64, enabled bool, version int64) (*AgentProfile, error) {
	base := (*AgentProfile)(nil)
	for _, row := range builtinProfiles() {
		if row.ID == id {
			base = row
			break
		}
	}
	if base == nil {
		return nil, apperr.NotFound("智能体")
	}
	current, err := appsettings.GetProfileSettings(s)
	if err != nil {
		return nil, err
	}
	idKey := strconv.FormatInt(id, 10)
	disabled := make([]string, 0, len(current.Disabled)+1)
	for _, key := range current.Disabled {
		if key == idKey {
			continue
		}
		disabled = append(disabled, key)
	}
	if !enabled {
		disabled = append(disabled, idKey)
	}
	next, err := appsettings.UpdateProfileSettings(s, disabled, version)
	if err != nil {
		return nil, err
	}
	return profileFromSettings(base, next), nil
}

// ResolveProfileForConversation 解析新建会话或首次对话使用的可用智能体；
// 指定 id 不存在返回 NOT_FOUND，停用或未配置提示词返回 AGENT_UNAVAILABLE。
func ResolveProfileForConversation(s *db.Session, profileID *int64) (*AgentProfile, error) {
	if profileID == nil || *profileID <= 0 {
		profile, err := DefaultProfile(s)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, agentUnavailable("暂无可用的智能体（已停用或未配置提示词），请联系管理员配置")
		}
		return profile, nil
	}
	profile, err := GetProfile(s, *profileID)
	if err != nil {
		return nil, err
	}
	if !profile.Enabled {
		return nil, agentUnavailable("智能体「" + profile.Name + "」已停用，请选择其他智能体")
	}
	if strings.TrimSpace(profile.SystemPrompt) == "" {
		return nil, agentUnavailable("智能体「" + profile.Name + "」未配置提示词，无法使用")
	}
	return profile, nil
}

// ResolveConversationProfile 解析已有会话的智能体配置：历史会话（agent_profile_id 为空或已不存在）回退默认可用智能体。
func ResolveConversationProfile(s *db.Session, conv *model.AgentConversation) (*AgentProfile, error) {
	if conv.AgentProfileID == nil {
		profile, err := DefaultProfile(s)
		if err != nil {
			return nil, err
		}
		if profile == nil {
			return nil, agentUnavailable("暂无可用的智能体（已停用或未配置提示词），请联系管理员配置")
		}
		return profile, nil
	}
	profile, err := GetProfile(s, *conv.AgentProfileID)
	if err != nil {
		// 历史会话引用的智能体 id 可能来自旧的管理端自定义智能体：回退默认可用智能体。
		fallback, fallbackErr := DefaultProfile(s)
		if fallbackErr != nil {
			return nil, fallbackErr
		}
		if fallback == nil {
			return nil, agentUnavailable("会话所属的智能体不存在或已删除")
		}
		return fallback, nil
	}
	if !profile.Enabled {
		return nil, agentUnavailable("智能体「" + profile.Name + "」已停用，请新建会话并选择其他智能体")
	}
	if strings.TrimSpace(profile.SystemPrompt) == "" {
		return nil, agentUnavailable("智能体「" + profile.Name + "」未配置提示词，无法使用")
	}
	return profile, nil
}
