// Copyright 2025, Command Line Inc.
// SPDX-License-Identifier: Apache-2.0

package aiusechat

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/wavetermdev/waveterm/pkg/aiusechat/uctypes"
	"github.com/wavetermdev/waveterm/pkg/waveobj"
	"github.com/wavetermdev/waveterm/pkg/wcore"
	"github.com/wavetermdev/waveterm/pkg/wshrpc"
	"github.com/wavetermdev/waveterm/pkg/wshrpc/wshclient"
	"github.com/wavetermdev/waveterm/pkg/wshutil"
	"github.com/wavetermdev/waveterm/pkg/wstore"
)

type TermGetScrollbackToolInput struct {
	WidgetId  string `json:"widget_id"`
	LineStart int    `json:"line_start,omitempty"`
	Count     int    `json:"count,omitempty"`
}

type CommandInfo struct {
	Command  string `json:"command"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exitcode,omitempty"`
}

type TermGetScrollbackToolOutput struct {
	TotalLines         int          `json:"totallines"`
	LineStart          int          `json:"linestart"`
	LineEnd            int          `json:"lineend"`
	ReturnedLines      int          `json:"returnedlines"`
	Content            string       `json:"content"`
	SinceLastOutputSec *int         `json:"sincelastoutputsec,omitempty"`
	HasMore            bool         `json:"hasmore"`
	NextStart          *int         `json:"nextstart"`
	LastCommand        *CommandInfo `json:"lastcommand,omitempty"`
}

func parseTermGetScrollbackInput(input any) (*TermGetScrollbackToolInput, error) {
	const (
		DefaultCount = 200
		MaxCount     = 1000
	)

	result := &TermGetScrollbackToolInput{
		LineStart: 0,
		Count:     0,
	}

	if input == nil {
		result.Count = DefaultCount
		return result, nil
	}

	inputBytes, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal input: %w", err)
	}

	if err := json.Unmarshal(inputBytes, result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal input: %w", err)
	}

	if result.Count == 0 {
		result.Count = DefaultCount
	}

	if result.Count < 0 {
		return nil, fmt.Errorf("count must be positive")
	}

	result.Count = min(result.Count, MaxCount)

	return result, nil
}

func getTermScrollbackOutput(tabId string, widgetId string, rpcData wshrpc.CommandTermGetScrollbackLinesData) (*TermGetScrollbackToolOutput, error) {
	ctx, cancelFn := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFn()

	fullBlockId, err := wcore.ResolveBlockIdFromPrefix(ctx, tabId, widgetId)
	if err != nil {
		return nil, err
	}

	rpcClient := wshclient.GetBareRpcClient()
	result, err := wshclient.TermGetScrollbackLinesCommand(
		rpcClient,
		rpcData,
		&wshrpc.RpcOpts{Route: wshutil.MakeFeBlockRouteId(fullBlockId)},
	)
	if err != nil {
		return nil, err
	}
	if result.ReadbackStatus != "" && result.ReadbackStatus != "ok" {
		return nil, fmt.Errorf("terminal readback unavailable: %s", result.ReadbackStatus)
	}

	content := strings.Join(result.Lines, "\n")
	var effectiveLineEnd int
	if rpcData.LastCommand {
		effectiveLineEnd = result.LineStart + len(result.Lines)
	} else {
		effectiveLineEnd = min(rpcData.LineEnd, result.TotalLines)
	}
	hasMore := effectiveLineEnd < result.TotalLines

	var sinceLastOutputSec *int
	if result.LastUpdated > 0 {
		sec := max(0, int((time.Now().UnixMilli()-result.LastUpdated)/1000))
		sinceLastOutputSec = &sec
	}

	var nextStart *int
	if hasMore {
		nextStart = &effectiveLineEnd
	}

	blockORef := waveobj.MakeORef(waveobj.OType_Block, fullBlockId)
	rtInfo := wstore.GetRTInfo(blockORef)

	var lastCommand *CommandInfo
	if rtInfo != nil && rtInfo.ShellIntegration && rtInfo.ShellLastCmd != "" {
		cmdInfo := &CommandInfo{
			Command: rtInfo.ShellLastCmd,
		}
		if rtInfo.ShellState == "running-command" {
			cmdInfo.Status = "running"
		} else if rtInfo.ShellState == "ready" {
			cmdInfo.Status = "completed"
			exitCode := rtInfo.ShellLastCmdExitCode
			cmdInfo.ExitCode = &exitCode
		}
		lastCommand = cmdInfo
	}

	return &TermGetScrollbackToolOutput{
		TotalLines:         result.TotalLines,
		LineStart:          result.LineStart,
		LineEnd:            effectiveLineEnd,
		ReturnedLines:      len(result.Lines),
		Content:            content,
		SinceLastOutputSec: sinceLastOutputSec,
		HasMore:            hasMore,
		NextStart:          nextStart,
		LastCommand:        lastCommand,
	}, nil
}

func GetTermGetScrollbackToolDefinition(tabId string) uctypes.ToolDefinition {
	return uctypes.ToolDefinition{
		Name:        "term_get_scrollback",
		DisplayName: "Get Terminal Scrollback",
		Description: "Fetch terminal scrollback from a widget as plain text. Index 0 is the most recent line; indices increase going upward (older lines). Also returns last command and exit code if shell integration is enabled.",
		ToolLogName: "term:getscrollback",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"widget_id": map[string]any{
					"type":        "string",
					"description": "8-character widget ID of the terminal widget",
				},
				"line_start": map[string]any{
					"type":        "integer",
					"minimum":     0,
					"description": "Logical start index where 0 = most recent line (default: 0).",
				},
				"count": map[string]any{
					"type":        "integer",
					"minimum":     1,
					"description": "Number of lines to return from line_start (default: 200).",
				},
			},
			"required":             []string{"widget_id"},
			"additionalProperties": false,
		},
		ToolCallDesc: func(input any, output any, toolUseData *uctypes.UIMessageDataToolUse) string {
			parsed, err := parseTermGetScrollbackInput(input)
			if err != nil {
				return fmt.Sprintf("error parsing input: %v", err)
			}

			if parsed.LineStart == 0 && parsed.Count == 200 {
				return fmt.Sprintf("reading terminal output from %s (most recent %d lines)", parsed.WidgetId, parsed.Count)
			}
			lineEnd := parsed.LineStart + parsed.Count
			return fmt.Sprintf("reading terminal output from %s (lines %d-%d)", parsed.WidgetId, parsed.LineStart, lineEnd)
		},
		ToolAnyCallback: func(input any, toolUseData *uctypes.UIMessageDataToolUse) (any, error) {
			parsed, err := parseTermGetScrollbackInput(input)
			if err != nil {
				return nil, err
			}

			lineEnd := parsed.LineStart + parsed.Count
			output, err := getTermScrollbackOutput(
				tabId,
				parsed.WidgetId,
				wshrpc.CommandTermGetScrollbackLinesData{
					LineStart:   parsed.LineStart,
					LineEnd:     lineEnd,
					LastCommand: false,
				},
			)
			if err != nil {
				return nil, fmt.Errorf("failed to get terminal scrollback: %w", err)
			}
			return output, nil
		},
	}
}

type TermCommandOutputToolInput struct {
	WidgetId string `json:"widget_id"`
}

func parseTermCommandOutputInput(input any) (*TermCommandOutputToolInput, error) {
	result := &TermCommandOutputToolInput{}

	if input == nil {
		return nil, fmt.Errorf("widget_id is required")
	}

	inputBytes, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal input: %w", err)
	}

	if err := json.Unmarshal(inputBytes, result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal input: %w", err)
	}

	if result.WidgetId == "" {
		return nil, fmt.Errorf("widget_id is required")
	}

	return result, nil
}

type TermSendCommandToolInput struct {
	WidgetId      string `json:"widget_id"`
	Command       string `json:"command"`
	WaitForOutput *bool  `json:"wait_for_output,omitempty"`
}

type TermSendCommandToolOutput struct {
	Status         string                       `json:"status"`
	Dispatch       string                       `json:"dispatch"`
	Readback       string                       `json:"readback,omitempty"`
	Message        string                       `json:"message,omitempty"`
	WidgetId       string                       `json:"widget_id"`
	BlockId        string                       `json:"block_id,omitempty"`
	CommandPreview string                       `json:"command_preview,omitempty"`
	ElapsedMs      int64                        `json:"elapsed_ms,omitempty"`
	Polls          int                          `json:"polls,omitempty"`
	Output         *TermGetScrollbackToolOutput `json:"output,omitempty"`
}

type termOutputWaitResult struct {
	Output    *TermGetScrollbackToolOutput
	Readback  string
	Message   string
	Polls     int
	ElapsedMs int64
	Err       error
}

func parseTermSendCommandInput(input any) (*TermSendCommandToolInput, error) {
	result := &TermSendCommandToolInput{}
	if input == nil {
		return nil, fmt.Errorf("widget_id and command are required")
	}
	inputBytes, err := json.Marshal(input)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal input: %w", err)
	}
	if err := json.Unmarshal(inputBytes, result); err != nil {
		return nil, fmt.Errorf("failed to unmarshal input: %w", err)
	}
	if result.WidgetId == "" {
		return nil, fmt.Errorf("widget_id is required")
	}
	if result.Command == "" {
		return nil, fmt.Errorf("command is required")
	}
	return result, nil
}

// waitForTermOutput polls the terminal scrollback after a command is sent and
// returns once the output has settled (or the shell reports the command
// completed), up to a max wait. This is far more reliable than a fixed sleep,
// especially for remote terminals where round-trip latency varies.
func waitForTermOutput(tabId string, widgetId string, fullBlockId string, toolUseData *uctypes.UIMessageDataToolUse) termOutputWaitResult {
	const (
		maxWait       = 15 * time.Second
		pollInterval  = 400 * time.Millisecond
		stableReadsTo = 3 // ~1.2s of no change before we consider output settled
	)

	start := time.Now()
	blockORef := waveobj.MakeORef(waveobj.OType_Block, fullBlockId)
	deadline := time.Now().Add(maxWait)

	// give the keystrokes time to reach the shell and start producing output
	time.Sleep(500 * time.Millisecond)

	var last *TermGetScrollbackToolOutput
	var lastErr error
	var prevContent string
	stableReads := 0
	sawRunning := false
	polls := 0

	for time.Now().Before(deadline) {
		polls++
		out, err := getTermScrollbackOutput(
			tabId,
			widgetId,
			wshrpc.CommandTermGetScrollbackLinesData{LineStart: 0, LineEnd: 50},
		)
		if err != nil {
			lastErr = err
			traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.readback.poll_error", map[string]any{
				"widget_id": widgetId,
				"block_id":  fullBlockId,
				"poll":      polls,
				"error":     safeTraceText(err.Error(), 500),
			})
			time.Sleep(pollInterval)
			continue
		}
		last = out
		lastErr = nil
		traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.readback.poll", map[string]any{
			"widget_id":      widgetId,
			"block_id":       fullBlockId,
			"poll":           polls,
			"total_lines":    out.TotalLines,
			"returned_lines": out.ReturnedLines,
			"last_updated":   out.SinceLastOutputSec,
			"has_last_cmd":   out.LastCommand != nil,
		})

		rtInfo := wstore.GetRTInfo(blockORef)
		if rtInfo != nil && rtInfo.ShellIntegration {
			if rtInfo.ShellState == "running-command" {
				sawRunning = true
			} else if rtInfo.ShellState == "ready" && sawRunning {
				return termOutputWaitResult{
					Output:    out,
					Readback:  "shell_completed",
					Polls:     polls,
					ElapsedMs: time.Since(start).Milliseconds(),
				}
			}
		}

		if out.Content == prevContent {
			stableReads++
			if stableReads >= stableReadsTo {
				readback := "settled"
				message := "Output settled, but shell completion was not observed."
				if out.TotalLines == 0 && out.ReturnedLines == 0 {
					readback = "empty_settled"
					message = "Terminal readback returned no lines; command execution cannot be proven from output."
				}
				return termOutputWaitResult{
					Output:    out,
					Readback:  readback,
					Message:   message,
					Polls:     polls,
					ElapsedMs: time.Since(start).Milliseconds(),
				}
			}
		} else {
			stableReads = 0
			prevContent = out.Content
		}
		time.Sleep(pollInterval)
	}

	if last != nil {
		return termOutputWaitResult{
			Output:    last,
			Readback:  "timeout_with_output",
			Message:   "Timed out waiting for terminal output to settle; returning the latest observed output.",
			Polls:     polls,
			ElapsedMs: time.Since(start).Milliseconds(),
		}
	}
	return termOutputWaitResult{
		Readback:  "unavailable",
		Message:   "Command was sent, but terminal output could not be read back.",
		Polls:     polls,
		ElapsedMs: time.Since(start).Milliseconds(),
		Err:       lastErr,
	}
}

func GetTermSendCommandToolDefinition(tabId string) uctypes.ToolDefinition {
	return uctypes.ToolDefinition{
		Name:        "term_send_command",
		DisplayName: "Run Command in Terminal",
		Description: "Execute a shell command in an open terminal widget. Sends the command text followed by Enter. If wait_for_output is true, returns the terminal scrollback after a short delay so you can see the result. Requires user approval before execution.",
		ToolLogName: "term:sendcommand",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"widget_id": map[string]any{
					"type":        "string",
					"description": "8-character widget ID of the terminal widget to run the command in",
				},
				"command": map[string]any{
					"type":        "string",
					"description": "The shell command to execute",
				},
				"wait_for_output": map[string]any{
					"type":        "boolean",
					"description": "If true, wait briefly and return terminal output after the command runs (default: true)",
				},
			},
			"required":             []string{"widget_id", "command"},
			"additionalProperties": false,
		},
		ToolCallDesc: func(input any, output any, toolUseData *uctypes.UIMessageDataToolUse) string {
			parsed, err := parseTermSendCommandInput(input)
			if err != nil {
				return fmt.Sprintf("error parsing input: %v", err)
			}
			return fmt.Sprintf("running in terminal %s: %s", parsed.WidgetId, parsed.Command)
		},
		ToolApproval: func(input any) string {
			return uctypes.ApprovalNeedsApproval
		},
		ToolAnyCallback: func(input any, toolUseData *uctypes.UIMessageDataToolUse) (any, error) {
			start := time.Now()
			parsed, err := parseTermSendCommandInput(input)
			if err != nil {
				return nil, err
			}
			traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.command.parsed", map[string]any{
				"widget_id":       parsed.WidgetId,
				"command_preview": safeTraceText(parsed.Command, 200),
				"command_len":     len(parsed.Command),
				"wait_for_output": parsed.WaitForOutput == nil || *parsed.WaitForOutput,
			})

			ctx, cancelFn := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancelFn()

			fullBlockId, err := wcore.ResolveBlockIdFromPrefix(ctx, tabId, parsed.WidgetId)
			if err != nil {
				traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.block.resolve_error", map[string]any{
					"widget_id": parsed.WidgetId,
					"error":     safeTraceText(err.Error(), 500),
				})
				return nil, fmt.Errorf("terminal widget %q not found: %w", parsed.WidgetId, err)
			}
			traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.block.resolved", map[string]any{
				"widget_id": parsed.WidgetId,
				"block_id":  fullBlockId,
			})

			inputBytes := []byte(parsed.Command + "\r")
			inputData64 := base64.StdEncoding.EncodeToString(inputBytes)

			rpcClient := wshclient.GetBareRpcClient()
			traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.controller_input.start", map[string]any{
				"widget_id":   parsed.WidgetId,
				"block_id":    fullBlockId,
				"input_bytes": len(inputBytes),
			})
			err = wshclient.ControllerInputCommand(
				rpcClient,
				wshrpc.CommandBlockInputData{
					BlockId:     fullBlockId,
					InputData64: inputData64,
				},
				&wshrpc.RpcOpts{},
			)
			if err != nil {
				traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.controller_input.error", map[string]any{
					"widget_id": parsed.WidgetId,
					"block_id":  fullBlockId,
					"error":     safeTraceText(err.Error(), 500),
				})
				return nil, fmt.Errorf("failed to send command to terminal: %w", err)
			}
			traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.controller_input.accepted", map[string]any{
				"widget_id":  parsed.WidgetId,
				"block_id":   fullBlockId,
				"elapsed_ms": time.Since(start).Milliseconds(),
			})

			waitForOutput := parsed.WaitForOutput == nil || *parsed.WaitForOutput
			if waitForOutput {
				waitResult := waitForTermOutput(tabId, parsed.WidgetId, fullBlockId, toolUseData)
				status := "sent_unverified"
				if waitResult.Readback == "shell_completed" || waitResult.Readback == "settled" {
					status = "sent_observed"
				}
				if waitResult.Readback == "unavailable" || waitResult.Readback == "empty_settled" {
					status = "sent_unverified"
				}
				message := waitResult.Message
				if message == "" {
					message = "Command was sent and terminal output was observed."
				}
				traceAITool(toolUseData.TraceId, toolUseData.ChatId, "", toolUseData.ToolCallId, "terminal.command.result", map[string]any{
					"widget_id":  parsed.WidgetId,
					"block_id":   fullBlockId,
					"status":     status,
					"readback":   waitResult.Readback,
					"polls":      waitResult.Polls,
					"elapsed_ms": waitResult.ElapsedMs,
					"error": func() string {
						if waitResult.Err == nil {
							return ""
						}
						return safeTraceText(waitResult.Err.Error(), 500)
					}(),
				})
				return TermSendCommandToolOutput{
					Status:         status,
					Dispatch:       "controller_input_accepted",
					Readback:       waitResult.Readback,
					Message:        message,
					WidgetId:       parsed.WidgetId,
					BlockId:        fullBlockId,
					CommandPreview: safeTraceText(parsed.Command, 200),
					ElapsedMs:      waitResult.ElapsedMs,
					Polls:          waitResult.Polls,
					Output:         waitResult.Output,
				}, nil
			}

			return TermSendCommandToolOutput{
				Status:         "sent_unverified",
				Dispatch:       "controller_input_accepted",
				Readback:       "not_requested",
				Message:        "Command was sent, but output readback was not requested.",
				WidgetId:       parsed.WidgetId,
				BlockId:        fullBlockId,
				CommandPreview: safeTraceText(parsed.Command, 200),
				ElapsedMs:      time.Since(start).Milliseconds(),
			}, nil
		},
	}
}

func GetTermCommandOutputToolDefinition(tabId string) uctypes.ToolDefinition {
	return uctypes.ToolDefinition{
		Name:        "term_command_output",
		DisplayName: "Get Last Command Output",
		Description: "Retrieve output from the most recent command in a terminal widget. Requires shell integration to be enabled. Returns the command text, exit code, and up to 1000 lines of output.",
		ToolLogName: "term:commandoutput",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"widget_id": map[string]any{
					"type":        "string",
					"description": "8-character widget ID of the terminal widget",
				},
			},
			"required":             []string{"widget_id"},
			"additionalProperties": false,
		},
		ToolCallDesc: func(input any, output any, toolUseData *uctypes.UIMessageDataToolUse) string {
			parsed, err := parseTermCommandOutputInput(input)
			if err != nil {
				return fmt.Sprintf("error parsing input: %v", err)
			}
			return fmt.Sprintf("reading last command output from %s", parsed.WidgetId)
		},
		ToolAnyCallback: func(input any, toolUseData *uctypes.UIMessageDataToolUse) (any, error) {
			parsed, err := parseTermCommandOutputInput(input)
			if err != nil {
				return nil, err
			}

			ctx, cancelFn := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancelFn()

			fullBlockId, err := wcore.ResolveBlockIdFromPrefix(ctx, tabId, parsed.WidgetId)
			if err != nil {
				return nil, err
			}

			blockORef := waveobj.MakeORef(waveobj.OType_Block, fullBlockId)
			rtInfo := wstore.GetRTInfo(blockORef)
			if rtInfo == nil || !rtInfo.ShellIntegration {
				return nil, fmt.Errorf("shell integration is not enabled for this terminal")
			}

			output, err := getTermScrollbackOutput(
				tabId,
				parsed.WidgetId,
				wshrpc.CommandTermGetScrollbackLinesData{
					LastCommand: true,
				},
			)
			if err != nil {
				return nil, fmt.Errorf("failed to get command output: %w", err)
			}
			return output, nil
		},
	}
}
