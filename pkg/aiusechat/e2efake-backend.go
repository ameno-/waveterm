// Copyright 2026, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package aiusechat

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/wavetermdev/waveterm/pkg/aiusechat/uctypes"
	"github.com/wavetermdev/waveterm/pkg/web/sse"
)

type e2eFakeBackend struct{}

type e2eFakeMessage struct {
	MessageId string            `json:"messageid"`
	Role      string            `json:"role"`
	Text      string            `json:"text,omitempty"`
	Usage     *uctypes.AIUsage  `json:"usage,omitempty"`
	ToolData  map[string]string `json:"tooldata,omitempty"`
}

func (m *e2eFakeMessage) GetMessageId() string {
	return m.MessageId
}

func (m *e2eFakeMessage) GetUsage() *uctypes.AIUsage {
	return m.Usage
}

func (m *e2eFakeMessage) GetRole() string {
	return m.Role
}

func (b *e2eFakeBackend) RunChatStep(
	ctx context.Context,
	sseHandler *sse.SSEHandlerCh,
	chatOpts uctypes.WaveChatOpts,
	cont *uctypes.WaveContinueResponse,
) (*uctypes.WaveStopReason, []uctypes.GenAIMessage, *uctypes.RateLimitInfo, error) {
	select {
	case <-ctx.Done():
		return &uctypes.WaveStopReason{Kind: uctypes.StopKindCanceled}, nil, nil, ctx.Err()
	default:
	}

	msgID := "e2e-assistant-" + uuid.NewString()
	textID := "e2e-text-" + uuid.NewString()
	text := "E2E fake AI response received."
	if cont != nil {
		text = fmt.Sprintf("E2E fake AI continued from %s.", cont.ContinueFromKind)
	}

	_ = sseHandler.AiMsgStart(msgID)
	_ = sseHandler.AiMsgStartStep()
	_ = sseHandler.AiMsgTextStart(textID)
	_ = sseHandler.AiMsgTextDelta(textID, text)
	_ = sseHandler.AiMsgTextEnd(textID)
	_ = sseHandler.AiMsgFinishStep()

	usage := &uctypes.AIUsage{
		APIType:      uctypes.APIType_E2EFake,
		Model:        chatOpts.Config.Model,
		InputTokens:  1,
		OutputTokens: 1,
	}
	_ = sseHandler.AiMsgFinish("stop", usage)
	return &uctypes.WaveStopReason{Kind: uctypes.StopKindDone, RawReason: "stop"}, []uctypes.GenAIMessage{
		&e2eFakeMessage{
			MessageId: msgID,
			Role:      "assistant",
			Text:      text,
			Usage:     usage,
		},
	}, nil, nil
}

func (b *e2eFakeBackend) UpdateToolUseData(chatId string, toolCallId string, toolUseData uctypes.UIMessageDataToolUse) error {
	return nil
}

func (b *e2eFakeBackend) RemoveToolUseCall(chatId string, toolCallId string) error {
	return nil
}

func (b *e2eFakeBackend) ConvertToolResultsToNativeChatMessage(toolResults []uctypes.AIToolResult) ([]uctypes.GenAIMessage, error) {
	msgs := make([]uctypes.GenAIMessage, 0, len(toolResults))
	for _, result := range toolResults {
		msgs = append(msgs, &e2eFakeMessage{
			MessageId: "e2e-tool-result-" + result.ToolUseID,
			Role:      "tool",
			Text:      result.Text,
			ToolData: map[string]string{
				"name":  result.ToolName,
				"error": result.ErrorText,
			},
		})
	}
	return msgs, nil
}

func (b *e2eFakeBackend) ConvertAIMessageToNativeChatMessage(message uctypes.AIMessage) (uctypes.GenAIMessage, error) {
	var textParts []string
	for _, part := range message.Parts {
		if part.Type == uctypes.AIMessagePartTypeText {
			textParts = append(textParts, part.Text)
		}
	}
	return &e2eFakeMessage{
		MessageId: message.MessageId,
		Role:      "user",
		Text:      strings.Join(textParts, "\n"),
	}, nil
}

func (b *e2eFakeBackend) GetFunctionCallInputByToolCallId(aiChat uctypes.AIChat, toolCallId string) *uctypes.AIFunctionCallInput {
	return nil
}

func (b *e2eFakeBackend) ConvertAIChatToUIChat(aiChat uctypes.AIChat) (*uctypes.UIChat, error) {
	uiChat := &uctypes.UIChat{
		ChatId:     aiChat.ChatId,
		APIType:    aiChat.APIType,
		Model:      aiChat.Model,
		APIVersion: aiChat.APIVersion,
		Messages:   make([]uctypes.UIMessage, 0, len(aiChat.NativeMessages)),
	}
	for _, nativeMsg := range aiChat.NativeMessages {
		msg, ok := nativeMsg.(*e2eFakeMessage)
		if !ok {
			return nil, fmt.Errorf("unexpected e2e fake message type %T", nativeMsg)
		}
		uiChat.Messages = append(uiChat.Messages, uctypes.UIMessage{
			ID:   msg.MessageId,
			Role: msg.Role,
			Parts: []uctypes.UIMessagePart{
				{
					Type:  "text",
					Text:  msg.Text,
					State: "done",
				},
			},
		})
	}
	return uiChat, nil
}
