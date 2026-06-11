// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package aiusechat

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wavetermdev/waveterm/pkg/util/utilfn"
	"github.com/wavetermdev/waveterm/pkg/wavebase"
)

const aiTraceLogFileName = "ai-trace.jsonl"

var aiTraceWriteLock sync.Mutex

type aiTraceEvent struct {
	Ts         string         `json:"ts"`
	TraceId    string         `json:"traceid"`
	ChatId     string         `json:"chatid,omitempty"`
	StepId     string         `json:"stepid,omitempty"`
	ToolCallId string         `json:"toolcallid,omitempty"`
	Event      string         `json:"event"`
	Data       map[string]any `json:"data,omitempty"`
}

func newAITraceId() string {
	return uuid.NewString()
}

func aiTraceLogPath() string {
	configDir := wavebase.GetWaveConfigDir()
	if configDir == "" {
		return ""
	}
	return filepath.Join(configDir, "logs", aiTraceLogFileName)
}

func writeAITraceEvent(evt aiTraceEvent) {
	if evt.TraceId == "" {
		return
	}
	if evt.Ts == "" {
		evt.Ts = time.Now().UTC().Format(time.RFC3339Nano)
	}
	logPath := aiTraceLogPath()
	if logPath == "" {
		return
	}
	data, err := json.Marshal(evt)
	if err != nil {
		log.Printf("ai trace marshal error: %v", err)
		return
	}
	data = append(data, '\n')

	aiTraceWriteLock.Lock()
	defer aiTraceWriteLock.Unlock()

	if err := os.MkdirAll(filepath.Dir(logPath), 0700); err != nil {
		log.Printf("ai trace mkdir error: %v", err)
		return
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		log.Printf("ai trace open error: %v", err)
		return
	}
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		log.Printf("ai trace write error: %v", err)
	}
}

func traceAI(traceId string, chatId string, event string, data map[string]any) {
	writeAITraceEvent(aiTraceEvent{
		TraceId: traceId,
		ChatId:  chatId,
		Event:   event,
		Data:    data,
	})
}

func traceAIStep(traceId string, chatId string, stepId string, event string, data map[string]any) {
	writeAITraceEvent(aiTraceEvent{
		TraceId: traceId,
		ChatId:  chatId,
		StepId:  stepId,
		Event:   event,
		Data:    data,
	})
}

func traceAITool(traceId string, chatId string, stepId string, toolCallId string, event string, data map[string]any) {
	writeAITraceEvent(aiTraceEvent{
		TraceId:    traceId,
		ChatId:     chatId,
		StepId:     stepId,
		ToolCallId: toolCallId,
		Event:      event,
		Data:       data,
	})
}

func safeTraceText(s string, maxLen int) string {
	return utilfn.TruncateString(s, maxLen)
}
