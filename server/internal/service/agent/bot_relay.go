package agent

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/apperr"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/db"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/lifecycle"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/model"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/redisx"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/agent/wechatbot"
	"github.com/Sakana-1314/Electrical-Manager/server/internal/service/common"
)

const (
	// botTestPollTimeout 供契约测试手动驱动一轮时使用；常驻任务按上游 longpolling_timeout_ms 长轮询（缺省 35 秒）。
	botTestPollTimeout   = 5 * time.Second
	botReconcileInterval = 30 * time.Second
	botLockTTL           = 90 * time.Second
	botMaxInboundRunes   = 8000
	// botTypingRefresh 与腾讯客户端一致：「正在输入」每 10 秒续期一次，直到回复发出。
	botTypingRefresh = 10 * time.Second
	botTypingTimeout = 10 * time.Second
	// botEmptyBatchPause 防止上游偶发立刻返回空批次时热循环。
	botEmptyBatchPause     = time.Second
	botMediaHint           = "暂时只能处理文字消息（语音转文字可用），请发送文字或 /help 查看命令。"
	botUnboundSenderHint   = "该微信账号尚未绑定系统账号，请先在网页端「智能体」页完成绑定。"
	botTooLongHint         = "消息过长，请控制在 8000 字以内。"
	botUnknownContentReply = "（没有生成内容）"
)

func init() {
	lifecycle.Worker("agent-wechat-bot", nil, RunWeChatBotWorker)
}

var botNotify = make(chan struct{}, 1)

// NotifyBotBindingChanged 通知后台任务立即对账（绑定 / 解绑后调用）。
func NotifyBotBindingChanged() {
	select {
	case botNotify <- struct{}{}:
	default:
	}
}

type botWorkerEntry struct {
	cancel context.CancelFunc
	gen    int64
}

type botManagerState struct {
	mu      sync.Mutex
	workers map[int64]botWorkerEntry
	gen     int64
	wg      sync.WaitGroup
}

var botManager = &botManagerState{workers: map[int64]botWorkerEntry{}}

// RunWeChatBotWorker 每 30 秒（或收到绑定变更通知时）对账一次：为新增 ACTIVE 绑定启动长轮询，
// 为删除 / 失效绑定取消；进程退出时全部取消并等待结束。
func RunWeChatBotWorker(ctx context.Context) {
	defer botManager.stopAll()
	ticker := time.NewTicker(botReconcileInterval)
	defer ticker.Stop()
	for {
		botManager.reconcile(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-botNotify:
		}
	}
}

func (m *botManagerState) reconcile(ctx context.Context) {
	bindings, err := loadActiveBotBindings(ctx)
	if err != nil {
		slog.Error("agent wechat bot reconcile failed", "error", err)
		return
	}
	active := make(map[int64]model.AgentBotBinding, len(bindings))
	for _, binding := range bindings {
		active[binding.ID] = binding
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, entry := range m.workers {
		if _, ok := active[id]; !ok {
			entry.cancel()
			delete(m.workers, id)
		}
	}
	for id, binding := range active {
		if _, ok := m.workers[id]; ok {
			continue
		}
		m.gen++
		gen := m.gen
		workerCtx, cancel := context.WithCancel(ctx)
		m.workers[id] = botWorkerEntry{cancel: cancel, gen: gen}
		m.wg.Add(1)
		item := binding
		go func() {
			defer m.wg.Done()
			defer func() {
				if r := recover(); r != nil {
					slog.Error("agent wechat bot worker panicked", "binding_id", item.ID, "panic", r)
				}
				m.mu.Lock()
				if entry, ok := m.workers[item.ID]; ok && entry.gen == gen {
					delete(m.workers, item.ID)
				}
				m.mu.Unlock()
			}()
			runBotBindingLoop(workerCtx, item)
		}()
	}
}

func (m *botManagerState) stopAll() {
	m.mu.Lock()
	for id, entry := range m.workers {
		entry.cancel()
		delete(m.workers, id)
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func loadActiveBotBindings(ctx context.Context) ([]model.AgentBotBinding, error) {
	s := db.SystemSession(ctx)
	defer s.Close()
	return ListActiveBotBindings(s, BotProviderWeChatClaw)
}

// botSession 是一个绑定在轮询期间的运行态：协议客户端与 typing ticket 缓存。
type botSession struct {
	binding model.AgentBotBinding
	client  *wechatbot.Client
	tickets *typingTickets
}

func newBotSession(binding model.AgentBotBinding, token string) *botSession {
	return &botSession{
		binding: binding,
		client:  wechatbot.New(token, binding.BaseURL, config.S.AgentWeChatBotClientVersion),
		tickets: &typingTickets{entries: map[string]*typingTicketEntry{}},
	}
}

func runBotBindingLoop(ctx context.Context, binding model.AgentBotBinding) {
	token := decryptBotToken(&binding)
	if token == "" {
		_ = markBotBindingExpired(ctx, binding.ID, "凭证无法解密，请重新绑定")
		return
	}
	if !redisx.Ready() {
		slog.Warn("agent wechat bot skipped: redis unavailable", "binding_id", binding.ID)
		return
	}
	lock, ok, err := redisx.Default.TryLock(ctx, redisx.Key("lock", "agent-bot-binding", strconv.FormatInt(binding.ID, 10)), botLockTTL)
	if err != nil {
		slog.Warn("agent wechat bot lock failed", "binding_id", binding.ID, "error", err)
		return
	}
	if !ok {
		// 其它实例正在轮询；下次对账再试。
		return
	}
	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()
	defer func() {
		relCtx, relCancel := context.WithTimeout(context.Background(), time.Second)
		defer relCancel()
		_ = lock.Release(relCtx)
	}()
	go func() {
		ticker := time.NewTicker(botLockTTL / 3)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if err := lock.Renew(runCtx); err != nil {
					slog.Warn("agent wechat bot lock lost", "binding_id", binding.ID)
					runCancel()
					return
				}
			}
		}
	}()

	session := newBotSession(binding, token)
	notifyCtx, notifyCancel := context.WithTimeout(runCtx, botTypingTimeout)
	_ = session.client.NotifyStart(notifyCtx)
	notifyCancel()
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), botTypingTimeout)
		defer stopCancel()
		_ = session.client.NotifyStop(stopCtx)
	}()

	cursor := binding.Cursor
	// 长轮询时长按上游建议（longpolling_timeout_ms）调整；客户端超时由 GetUpdates 按空批次处理。
	pollTimeout := wechatbot.DefaultLongPollTimeout
	backoff := time.Duration(0)
	for runCtx.Err() == nil {
		if !botBindingStillActive(runCtx, binding.ID) {
			return
		}
		updates, err := session.client.GetUpdates(runCtx, cursor, pollTimeout)
		if err != nil {
			if runCtx.Err() != nil {
				return
			}
			if errors.Is(err, wechatbot.ErrSessionExpired) {
				_ = markBotBindingExpired(runCtx, binding.ID, "微信 Bot 凭证已失效，需要重新绑定")
				slog.Info("agent wechat bot session expired", "binding_id", binding.ID)
				return
			}
			backoff = nextBotBackoff(backoff)
			slog.Warn("agent wechat bot poll failed", "binding_id", binding.ID, "error", err, "retry_in", backoff)
			if !sleepContext(runCtx, backoff) {
				return
			}
			continue
		}
		backoff = 0
		if updates.LongPoll > 0 {
			pollTimeout = updates.LongPoll
		}
		for _, msg := range updates.Messages {
			if runCtx.Err() != nil {
				return
			}
			processBotMessage(runCtx, session, msg)
		}
		if updates.Cursor != "" {
			if err := persistBotCursor(runCtx, binding.ID, updates.Cursor); err != nil {
				slog.Warn("agent wechat bot cursor persist failed", "binding_id", binding.ID, "error", err)
			} else {
				cursor = updates.Cursor
			}
		}
		if len(updates.Messages) == 0 {
			if !sleepContext(runCtx, botEmptyBatchPause) {
				return
			}
		}
	}
}

// RunWeChatBotOnce 供契约测试在 APP_DISABLE_WORKERS=1 下驱动一轮：对每个 ACTIVE 绑定取一批消息并处理。
func RunWeChatBotOnce(ctx context.Context) (bindings int, messages int, err error) {
	list, err := loadActiveBotBindings(ctx)
	if err != nil {
		return 0, 0, err
	}
	processed := 0
	for _, binding := range list {
		n, err := runBotBindingBatch(ctx, binding)
		if err != nil {
			return len(list), processed, err
		}
		processed += n
	}
	return len(list), processed, nil
}

func runBotBindingBatch(ctx context.Context, binding model.AgentBotBinding) (int, error) {
	token := decryptBotToken(&binding)
	if token == "" {
		return 0, markBotBindingExpired(ctx, binding.ID, "凭证无法解密，请重新绑定")
	}
	if !redisx.Ready() {
		return 0, nil
	}
	lock, ok, err := redisx.Default.TryLock(ctx, redisx.Key("lock", "agent-bot-binding", strconv.FormatInt(binding.ID, 10)), botLockTTL)
	if err != nil || !ok {
		return 0, err
	}
	defer func() {
		relCtx, relCancel := context.WithTimeout(context.Background(), time.Second)
		defer relCancel()
		_ = lock.Release(relCtx)
	}()
	session := newBotSession(binding, token)
	updates, err := session.client.GetUpdates(ctx, binding.Cursor, botTestPollTimeout)
	if err != nil {
		if errors.Is(err, wechatbot.ErrSessionExpired) {
			_ = markBotBindingExpired(ctx, binding.ID, "微信 Bot 凭证已失效，需要重新绑定")
			return 0, nil
		}
		return 0, err
	}
	for _, msg := range updates.Messages {
		processBotMessage(ctx, session, msg)
	}
	if updates.Cursor != "" {
		if err := persistBotCursor(ctx, binding.ID, updates.Cursor); err != nil {
			return len(updates.Messages), err
		}
	}
	return len(updates.Messages), nil
}

// acceptBotMessage 判断一条入站消息是否需要处理：忽略生成中的分段帧（等最终帧）与机器人自己的消息
// （message_type=2 或 from 等于 bot_id）；message_type 缺省 / 为 1 的消息都处理，与腾讯客户端一致。
func acceptBotMessage(binding *model.AgentBotBinding, msg wechatbot.Message) bool {
	if strings.TrimSpace(msg.FromUserID) == "" {
		return false
	}
	if msg.MessageState == 1 {
		return false
	}
	if msg.MessageType == wechatbot.MessageTypeBot {
		return false
	}
	if botID := strings.TrimSpace(binding.BotID); botID != "" && msg.FromUserID == botID {
		return false
	}
	return true
}

// processBotMessage 处理一条入站消息：命令 → 直接回复；普通文字 → 跑一轮智能体对话。
func processBotMessage(ctx context.Context, session *botSession, msg wechatbot.Message) {
	binding := &session.binding
	if !acceptBotMessage(binding, msg) {
		return
	}
	from := strings.TrimSpace(msg.FromUserID)
	external := strings.TrimSpace(binding.ExternalUserID)
	if external != "" && from != external {
		sendBotReply(ctx, session.client, msg, botUnboundSenderHint)
		return
	}
	text, ok := msg.TextContent()
	if !ok {
		if msg.MediaKind != "" {
			sendBotReply(ctx, session.client, msg, botMediaHintFor(msg))
		}
		return
	}
	if utf8.RuneCountInString(text) > botMaxInboundRunes {
		sendBotReply(ctx, session.client, msg, botTooLongHint)
		return
	}
	// 命令只看正文本身，不带引用前缀。
	if reply, handled := handleBotCommand(ctx, binding, from, text); handled {
		sendBotReply(ctx, session.client, msg, reply)
		touchBotBinding(ctx, binding.ID)
		return
	}
	runBotTurn(ctx, session, msg, msg.AgentInput())
}

// runBotTurn 以绑定用户身份跑一轮智能体对话，并把最终文本回复到微信。
func runBotTurn(ctx context.Context, session *botSession, msg wechatbot.Message, text string) {
	if ctx.Err() != nil {
		return
	}
	binding := &session.binding
	turnID := botTurnID(binding.ID, msg.ID, msg.Seq)
	// 「正在输入」在准备回合之前就开始，并每 10 秒续期，直到回复发出后由 stopTyping 取消。
	stopTyping := session.holdTyping(ctx, msg.FromUserID, msg.ContextToken)
	defer stopTyping()

	s := db.NewSession(ctx)
	caller, err := botCaller(s, binding)
	if err != nil {
		s.Close()
		sendBotReply(ctx, session.client, msg, botCommandErrorText(err))
		return
	}
	conv, _, err := EnsureBotChatConversation(s, binding, msg.FromUserID)
	if err != nil {
		s.Close()
		sendBotReply(ctx, session.client, msg, botCommandErrorText(err))
		return
	}
	if err := s.Commit(); err != nil {
		s.Close()
		sendBotReply(ctx, session.client, msg, "保存会话失败，请稍后重试。")
		return
	}
	s.Close()

	leaseCtx, release, err := AcquireConversationLease(ctx, conv.ID)
	if err != nil {
		sendBotReply(ctx, session.client, msg, botCommandErrorText(err))
		return
	}
	defer release()

	prepared, err := PrepareTurn(leaseCtx, caller, conv.ID, turnID, text)
	if err != nil {
		if leaseCtx.Err() == nil {
			sendBotReply(ctx, session.client, msg, botCommandErrorText(err))
		}
		return
	}
	var content strings.Builder
	runErr := RunTurn(leaseCtx, prepared, func(event string, data any) error {
		if event != "delta" {
			return nil
		}
		if payload, ok := data.(map[string]any); ok {
			if delta, ok := payload["text"].(string); ok {
				content.WriteString(delta)
			}
		}
		return nil
	})
	if ctx.Err() != nil {
		return
	}
	// 微信不渲染折叠：去掉 <think>…</think> 思考过程，只发可见正文（规则与网页端一致）。
	reply := VisibleAnswer(content.String())
	if reply == "" {
		if runErr != nil {
			reply = botTurnErrorText(runErr)
		}
		if reply == "" {
			reply = botUnknownContentReply
		}
	} else if runErr != nil {
		reply += "\n（回答未生成完整）"
	}
	sendBotReply(ctx, session.client, msg, reply)
	touchBotBinding(ctx, binding.ID)
}

// holdTyping 在处理回合期间保持「正在输入」（每 10 秒续期）；返回的函数取消 typing（幂等，可反复调用）。
// 拿不到 ticket 或请求失败都静默跳过，不影响对话。
func (s *botSession) holdTyping(ctx context.Context, userID, contextToken string) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.sendTyping(ctx, userID, contextToken, true)
		ticker := time.NewTicker(botTypingRefresh)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.sendTyping(ctx, userID, contextToken, true)
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			cancel()
			<-done
			// 取消 typing 用独立 ctx：此时外层 runCtx 可能已经被取消。
			stopCtx, stopCancel := context.WithTimeout(context.Background(), botTypingTimeout)
			defer stopCancel()
			s.sendTyping(stopCtx, userID, contextToken, false)
		})
	}
}

func (s *botSession) sendTyping(ctx context.Context, userID, contextToken string, typing bool) {
	if ctx.Err() != nil {
		return
	}
	ticket := s.tickets.get(ctx, s.client, userID, contextToken)
	if ticket == "" {
		return
	}
	typingCtx, cancel := context.WithTimeout(ctx, botTypingTimeout)
	defer cancel()
	if err := s.client.SendTyping(typingCtx, userID, ticket, typing); err != nil && ctx.Err() == nil {
		slog.Debug("agent wechat bot typing failed", "to", maskBotExternalUserID(userID), "error", err)
	}
}

// typingTickets 缓存每个微信用户的 typing_ticket：成功后 24 小时内复用，失败按 2s→1h 退避重试，
// 期间继续返回上次拿到的 ticket（可能为空，表示跳过 typing）。
type typingTickets struct {
	mu      sync.Mutex
	entries map[string]*typingTicketEntry
}

type typingTicketEntry struct {
	ticket     string
	nextFetch  time.Time
	retryDelay time.Duration
}

const (
	botTicketTTL          = 24 * time.Hour
	botTicketInitialRetry = 2 * time.Second
	botTicketMaxRetry     = time.Hour
)

func (t *typingTickets) get(ctx context.Context, client *wechatbot.Client, userID, contextToken string) string {
	now := time.Now()
	t.mu.Lock()
	entry, ok := t.entries[userID]
	if !ok {
		entry = &typingTicketEntry{retryDelay: botTicketInitialRetry}
		t.entries[userID] = entry
	}
	cached, due := entry.ticket, !now.Before(entry.nextFetch)
	t.mu.Unlock()
	if !due {
		return cached
	}
	ticket, err := client.GetTypingTicket(ctx, userID, contextToken)
	now = time.Now()
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case ctx.Err() != nil && !errors.Is(err, wechatbot.ErrSessionExpired):
		// 回合已结束导致请求被取消：不算失败，下次需要时立即重试。
	case err != nil:
		entry.retryDelay = min(entry.retryDelay*2, botTicketMaxRetry)
		entry.nextFetch = now.Add(entry.retryDelay)
	default:
		entry.ticket = ticket
		entry.retryDelay = botTicketInitialRetry
		entry.nextFetch = now.Add(botTicketTTL)
	}
	return entry.ticket
}

// sendBotReply 把回复折成微信气泡可读的纯文本并分片发送；没有 context_token 时无法关联会话，放弃发送。
func sendBotReply(ctx context.Context, client *wechatbot.Client, msg wechatbot.Message, reply string) {
	if strings.TrimSpace(msg.ContextToken) == "" {
		slog.Warn("agent wechat bot reply skipped: missing context_token", "to", maskBotExternalUserID(msg.FromUserID), "message_id", msg.ID)
		return
	}
	chunks := splitBotReply(wechatbot.MarkdownToPlainText(reply))
	if len(chunks) == 0 {
		return
	}
	for _, chunk := range chunks {
		if ctx.Err() != nil {
			return
		}
		sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		_, err := client.SendText(sendCtx, msg.FromUserID, msg.ContextToken, chunk)
		cancel()
		if err != nil {
			slog.Warn("agent wechat bot reply failed", "to", maskBotExternalUserID(msg.FromUserID), "error", err)
			var apiErr *wechatbot.APIError
			if errors.Is(err, wechatbot.ErrContextTokenRequired) || (errors.As(err, &apiErr) && apiErr.Ret == -2) {
				// 缺少会话令牌、超出 24 小时窗口或频控：后续分片也发不出去，停止重试。
				return
			}
		}
	}
}

// botMediaHintFor 按媒体类型给出更具体的「暂不支持」提示。
func botMediaHintFor(msg wechatbot.Message) string {
	switch msg.MediaKind {
	case "file":
		if name := strings.TrimSpace(msg.FileName); name != "" {
			return "暂时只能处理文字消息，无法读取文件「" + name + "」，请发送文字或 /help 查看命令。"
		}
	case "video":
		return "暂时只能处理文字消息（语音转文字可用），视频无法处理，请发送文字或 /help 查看命令。"
	}
	return botMediaHint
}

func botTurnErrorText(err error) string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case "AGENT_NOT_CONFIGURED":
			return "智能体模型接口未配置，请联系管理员。"
		case "AGENT_UNAVAILABLE":
			return "暂无可用的智能体，请联系管理员在管理端配置。"
		case "PERMISSION_DENIED":
			return "当前账号没有使用智能体的权限，请联系管理员。"
		case "RESOURCE_BUSY":
			return "当前会话正在处理另一条消息，请稍后再试。"
		case "CONVERSATION_ARCHIVED":
			return "会话已归档，请发送 /clear 重新开始。"
		}
		return "生成失败，请稍后重试。"
	}
	var te *ToolError
	if errors.As(err, &te) && strings.TrimSpace(te.Message) != "" {
		return "生成失败：" + te.Message
	}
	return "生成失败，请稍后重试。"
}

// botTurnID 用微信消息 id 构造幂等键（同一消息重复投递时智能体只处理一次）。
func botTurnID(bindingID int64, messageID string, seq int64) string {
	raw := sanitizeTurnIDPart(messageID)
	if raw == "" {
		raw = "seq" + strconv.FormatInt(seq, 10) + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	}
	id := "wechat-" + strconv.FormatInt(bindingID, 10) + "-" + raw
	if len(id) > 64 {
		id = id[:64]
	}
	return id
}

func sanitizeTurnIDPart(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= 0x21 && r <= 0x7e && b.Len() < 32 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func persistBotCursor(ctx context.Context, bindingID int64, cursor string) error {
	s := db.SystemSession(ctx)
	defer s.Close()
	if err := UpdateBotCursor(s, bindingID, cursor); err != nil {
		return err
	}
	return s.Commit()
}

func markBotBindingExpired(ctx context.Context, bindingID int64, reason string) error {
	s := db.SystemSession(ctx)
	defer s.Close()
	if err := MarkBotBindingExpired(s, bindingID, reason); err != nil {
		return err
	}
	return s.Commit()
}

func touchBotBinding(ctx context.Context, bindingID int64) {
	s := db.SystemSession(ctx)
	defer s.Close()
	if err := TouchBotBinding(s, bindingID, common.UTCNow()); err != nil {
		slog.Warn("agent wechat bot touch failed", "binding_id", bindingID, "error", err)
		return
	}
	if err := s.Commit(); err != nil {
		slog.Warn("agent wechat bot touch commit failed", "binding_id", bindingID, "error", err)
	}
}

func botBindingStillActive(ctx context.Context, bindingID int64) bool {
	s := db.SystemSession(ctx)
	defer s.Close()
	binding, err := FindBotBindingByID(s, bindingID)
	if err != nil {
		return false
	}
	return binding != nil && binding.Status == BotStatusActive
}

func nextBotBackoff(current time.Duration) time.Duration {
	switch {
	case current <= 0:
		return 3 * time.Second
	case current < 5*time.Second:
		return 5 * time.Second
	case current < 10*time.Second:
		return 10 * time.Second
	default:
		return 30 * time.Second
	}
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
