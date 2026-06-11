// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package aiusechat

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/wavetermdev/waveterm/pkg/wavebase"
)

func TestWriteAITraceEventAppendsJSONL(t *testing.T) {
	oldConfigHome := wavebase.ConfigHome_VarCache
	defer func() {
		wavebase.ConfigHome_VarCache = oldConfigHome
	}()

	tmpDir := t.TempDir()
	wavebase.ConfigHome_VarCache = tmpDir

	writeAITraceEvent(aiTraceEvent{
		TraceId: "trace-1",
		ChatId:  "chat-1",
		Event:   "first",
		Data:    map[string]any{"n": 1},
	})
	writeAITraceEvent(aiTraceEvent{
		TraceId: "trace-1",
		ChatId:  "chat-1",
		Event:   "second",
		Data:    map[string]any{"n": 2},
	})

	logPath := filepath.Join(tmpDir, "logs", aiTraceLogFileName)
	f, err := os.Open(logPath)
	if err != nil {
		t.Fatalf("open trace log: %v", err)
	}
	defer f.Close()

	var events []aiTraceEvent
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var evt aiTraceEvent
		if err := json.Unmarshal(scanner.Bytes(), &evt); err != nil {
			t.Fatalf("unmarshal trace event: %v", err)
		}
		events = append(events, evt)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan trace log: %v", err)
	}

	if len(events) != 2 {
		t.Fatalf("expected 2 trace events, got %d", len(events))
	}
	if events[0].Event != "first" || events[1].Event != "second" {
		t.Fatalf("unexpected event order: %#v", events)
	}
	if events[0].Ts == "" || events[1].Ts == "" {
		t.Fatalf("expected timestamps to be populated: %#v", events)
	}
}

func TestWriteAITraceEventSkipsEmptyTraceId(t *testing.T) {
	oldConfigHome := wavebase.ConfigHome_VarCache
	defer func() {
		wavebase.ConfigHome_VarCache = oldConfigHome
	}()

	tmpDir := t.TempDir()
	wavebase.ConfigHome_VarCache = tmpDir

	writeAITraceEvent(aiTraceEvent{
		Event: "no-trace",
	})

	logPath := filepath.Join(tmpDir, "logs", aiTraceLogFileName)
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Fatalf("expected no trace log for empty trace id, stat err=%v", err)
	}
}
