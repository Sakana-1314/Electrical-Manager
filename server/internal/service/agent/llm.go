package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Sakana-1314/Electrical-Manager/server/internal/config"
)

// LLM 客户端：OpenAI 兼容的 /chat/completions 流式接口（支持 function/tool calling）。

type llmToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type llmTool struct {
	Type     string          `json:"type"`
	Function llmToolFunction `json:"function"`
}

type llmFuncCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type llmToolCall struct {
	ID       string      `json:"id"`
	Type     string      `json:"type"`
	Function llmFuncCall `json:"function"`
}

// llmMessage 是发给模型的一条消息。Content 为 string 或 nil（工具调用时没有文本）。
type llmMessage struct {
	Role       string        `json:"role"`
	Content    any           `json:"content"`
	ToolCalls  []llmToolCall `json:"tool_calls,omitempty"`
	ToolCallID string        `json:"tool_call_id,omitempty"`
	Name       string        `json:"name,omitempty"`
}

type llmChatRequest struct {
	Model    string       `json:"model"`
	Messages []llmMessage `json:"messages"`
	Tools    []llmTool    `json:"tools,omitempty"`
	Stream   bool         `json:"stream"`
}

type llmErrorBody struct {
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// LLMError 是模型接口调用失败。
type LLMError struct {
	Status  int
	Message string
}

func (e *LLMError) Error() string {
	if e.Status > 0 {
		return fmt.Sprintf("模型接口返回 HTTP %d：%s", e.Status, e.Message)
	}
	return e.Message
}

type llmStreamChunk struct {
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
}

// llmResult 是一次模型调用的结果（文本 + 完整工具调用列表）。
type llmResult struct {
	Content      string
	ToolCalls    []llmToolCall
	FinishReason string
}

var llmHTTPClient = &http.Client{Timeout: 5 * time.Minute, Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	MaxIdleConns:          20,
	IdleConnTimeout:       90 * time.Second,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 60 * time.Second,
}}

func llmConfigured() bool { return config.S.AgentLLM.Configured() }

// SetTestLLMConfig 运行时覆盖模型接口配置（仅测试钩子使用）。
func SetTestLLMConfig(enabled bool, baseURL, apiKey, model string) {
	if !enabled || (baseURL == "" && apiKey == "" && model == "") {
		config.S.AgentLLM = config.AgentLLMConfig{}
		return
	}
	config.S.AgentLLM = config.AgentLLMConfig{
		Enabled: enabled,
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		APIKey:  strings.TrimSpace(apiKey),
		Model:   strings.TrimSpace(model),
	}
}

func llmEndpoint() string {
	return strings.TrimRight(config.S.AgentLLM.BaseURL, "/") + "/chat/completions"
}

// streamLLM 调用模型并逐段回调文本增量；工具调用参数在流结束时合并返回。
func streamLLM(ctx context.Context, messages []llmMessage, tools []*Tool, onDelta func(string)) (*llmResult, error) {
	if !llmConfigured() {
		return nil, &LLMError{Status: 503, Message: "内置智能体模型接口尚未配置"}
	}
	reqBody := llmChatRequest{
		Model:    config.S.AgentLLM.Model,
		Messages: messages,
		Stream:   true,
	}
	for _, t := range tools {
		reqBody.Tools = append(reqBody.Tools, llmTool{
			Type: "function",
			Function: llmToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, llmEndpoint(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+config.S.AgentLLM.APIKey)

	resp, err := llmHTTPClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &LLMError{Message: "无法连接模型接口：" + err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		message := strings.TrimSpace(string(body))
		var parsed llmErrorBody
		if json.Unmarshal(body, &parsed) == nil && parsed.Error != nil && parsed.Error.Message != "" {
			message = parsed.Error.Message
		}
		if message == "" {
			message = resp.Status
		}
		return nil, &LLMError{Status: resp.StatusCode, Message: message}
	}

	result := &llmResult{}
	type partialCall struct {
		id, typ, name string
		args          strings.Builder
	}
	calls := map[int]*partialCall{}
	var order []int

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, "id:") || strings.HasPrefix(line, "retry:") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}
		var chunk llmStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, &LLMError{Message: "模型接口流式响应解析失败"}
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return nil, &LLMError{Message: chunk.Error.Message}
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				result.Content += choice.Delta.Content
				if onDelta != nil {
					onDelta(choice.Delta.Content)
				}
			}
			for _, tc := range choice.Delta.ToolCalls {
				pc, ok := calls[tc.Index]
				if !ok {
					pc = &partialCall{}
					calls[tc.Index] = pc
					order = append(order, tc.Index)
				}
				if tc.ID != "" {
					pc.id = tc.ID
				}
				if tc.Type != "" {
					pc.typ = tc.Type
				}
				if tc.Function.Name != "" {
					pc.name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					pc.args.WriteString(tc.Function.Arguments)
				}
			}
			if choice.FinishReason != nil && *choice.FinishReason != "" {
				result.FinishReason = *choice.FinishReason
			}
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &LLMError{Message: "读取模型接口响应失败：" + err.Error()}
	}
	for _, idx := range order {
		pc := calls[idx]
		if pc.name == "" {
			continue
		}
		args := strings.TrimSpace(pc.args.String())
		if args == "" {
			args = "{}"
		}
		typ := pc.typ
		if typ == "" {
			typ = "function"
		}
		id := pc.id
		if id == "" {
			id = fmt.Sprintf("call_%d", idx)
		}
		result.ToolCalls = append(result.ToolCalls, llmToolCall{
			ID: id, Type: typ,
			Function: llmFuncCall{Name: pc.name, Arguments: args},
		})
	}
	return result, nil
}
