package agentrun

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"github.com/oagentkit/llm/llmtest"
)

// eino v0.9.24 新特性采纳：adk.SetToolReturnDirectly——工具在执行中请求
// 「本次结果直接作为终稿返回，不经模型总结」。本测试钉住该特性穿透
// agentrun.Run 全栈可用（工具包装/别名/事件面不破坏 ctx 契约），以及
// 采纳后的派发形态：终稿=工具结果**原文**（JSON 原样直通，不做解包——
// 结构化提取是调用方的事），EventText 恰好一次且等于终稿。

type directIn struct {
	Mark string `json:"mark" jsonschema:"description=标记"`
}
type directOut struct {
	Answer string `json:"answer"`
}

func TestRunToolReturnDirectly(t *testing.T) {
	st, err := utils.InferTool("emit_final", "直接返回终稿",
		func(ctx context.Context, in *directIn) (*directOut, error) {
			// 工具执行中请求直接返回（eino v0.9.24 契约：必须在
			// ChatModelAgent 工具执行 ctx 内调用）
			if err := adk.SetToolReturnDirectly(ctx); err != nil {
				return nil, err
			}
			return &directOut{Answer: "FINAL:" + in.Mark}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	_ = tool.BaseTool(st)

	model := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{ToolCalls: llmtest.ToolCall("emit_final", `{"mark":"v0924"}`)},
	}}}

	var events []Event
	out, err := Run(context.Background(), Config{
		Name: "probe", Instruction: "调用 emit_final", Model: model,
		Tools: []tool.BaseTool{st},
	}, "调用 emit_final", WithOnEvent(func(ev Event) { events = append(events, ev) }))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// 直接返回语义：终稿 = 工具结果**原文**（JSON 原样直通，不经模型总结、
	// 不做解包——结构化提取是调用方的事）。
	if !strings.Contains(out, "FINAL:v0924") {
		t.Fatalf("终稿应含工具结果原文：out=%q", out)
	}
	if !strings.Contains(out, `"answer"`) {
		t.Fatalf("终稿应是工具结果原文（JSON 原样直通）：out=%q", out)
	}

	// 事件面：EventText 恰好一次且等于终稿（采纳后的派发形态）；
	// EventToolResult 照常外发（观测面不因直接返回而缺事件）。
	var texts []string
	var toolResults int
	for _, ev := range events {
		switch ev.Type {
		case EventText:
			texts = append(texts, ev.Text)
		case EventToolResult:
			toolResults++
		}
	}
	if len(texts) != 1 || texts[0] != out {
		t.Fatalf("EventText 应恰好一次且等于终稿：texts=%q out=%q", texts, out)
	}
	if toolResults != 1 {
		t.Fatalf("EventToolResult 应恰好一次：got %d", toolResults)
	}
}

