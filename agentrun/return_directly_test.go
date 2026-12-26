package agentrun

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"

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

// emptyDirectTool 直接返回任意原文的工具：用于验证空/仅空白结果的直接返回
// 分类（agent#245/#246）。
type emptyDirectTool struct {
	name string
	out  string
}

func (t *emptyDirectTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: t.name,
		Desc: "请求直接返回并吐出指定原文",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"note": {Type: schema.String, Desc: "忽略"},
		}),
	}, nil
}

func (t *emptyDirectTool) InvokableRun(ctx context.Context, _ string, _ ...tool.Option) (string, error) {
	if err := adk.SetToolReturnDirectly(ctx); err != nil {
		return "", err
	}
	return t.out, nil
}

// TestRunToolReturnDirectly_EmptyResultEmptyContent：SetToolReturnDirectly 且
// 工具结果为 "" / 仅空白时，直接返回形态仍成立——终稿为空按空终稿口径报
// FinalMissingError{EmptyContent:true}（「最终答复为空」），而不是被空文本
// 挡掉判据误报 EmptyContent:false（「未产出最终文本」，agent#245/#246）。
func TestRunToolReturnDirectly_EmptyResultEmptyContent(t *testing.T) {
	const toolName = "direct_blank"
	for _, tc := range []struct {
		name  string
		out   string
		textN int // EventText 次数：与 assistant 终稿同口径（仅非空文本外发）
	}{
		{"空串", "", 0},
		{"仅空白", "  \n\t ", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
				{ToolCalls: llmtest.ToolCall(toolName, `{"note":"x"}`)},
			}}}
			var textEvents []string
			out, err := Run(context.Background(), Config{
				Name: "probe", Instruction: "调用 " + toolName, Model: model,
				Tools: []tool.BaseTool{&emptyDirectTool{name: toolName, out: tc.out}},
			}, "调用 "+toolName, WithOnEvent(func(ev Event) {
				if ev.Type == EventText {
					textEvents = append(textEvents, ev.Text)
				}
			}))
			if out != "" {
				t.Fatalf("空结果直接返回不应产出终稿文本：out=%q", out)
			}
			var fme *FinalMissingError
			if !errors.As(err, &fme) {
				t.Fatalf("空结果直接返回应报 *FinalMissingError，实际 %T: %v", err, err)
			}
			if !fme.EmptyContent {
				t.Fatalf("空结果直接返回应归 EmptyContent=true（最终答复为空），实际 %+v", fme)
			}
			if len(textEvents) != tc.textN {
				t.Fatalf("EventText 应恰好 %d 次（与 assistant 终稿同口径），实际 %d 次：%q", tc.textN, len(textEvents), textEvents)
			}
			if tc.textN > 0 && textEvents[0] != tc.out {
				t.Fatalf("EventText 文本应等于工具结果原文：got %q want %q", textEvents[0], tc.out)
			}
		})
	}
}
