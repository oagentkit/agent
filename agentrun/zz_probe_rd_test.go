package agentrun

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"

	"github.com/oagentkit/llm/llmtest"
)

func TestZZRawAdkDirectReturn(t *testing.T) {
	st, err := utils.InferTool("emit_final", "直接返回终稿",
		func(ctx context.Context, in *directIn) (*directOut, error) {
			if err := adk.SetToolReturnDirectly(ctx); err != nil {
				t.Logf("SetToolReturnDirectly err=%v", err)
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

	ag, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name:        "probe",
		Instruction: "调用 emit_final",
		Model:       model,
		ToolsConfig: adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: []tool.BaseTool{st}}},
		MaxIterations: 3,
	})
	if err != nil {
		t.Fatalf("adk agent: %v", err)
	}
	runner := adk.NewRunner(context.Background(), adk.RunnerConfig{Agent: ag, EnableStreaming: false})
	iter := runner.Query(context.Background(), "调用 emit_final")
	n := 0
	for {
		ev, ok := iter.Next()
		if !ok {
			t.Log("iter done")
			break
		}
		n++
		role, content := "nil", ""
		act := "nil"
		if ev.Output != nil && ev.Output.MessageOutput != nil {
			if mv := ev.Output.MessageOutput; mv.Message != nil {
				role = string(mv.Message.Role)
				content = mv.Message.Content
			}
		}
		if ev.Action != nil {
			if ev.Action.BreakLoop != nil {
				act = "BreakLoop"
			}
			if ev.Action.Exit {
				act = "Exit"
			}
		}
		t.Logf("ev[%d] agent=%q role=%s action=%s content=%.60q", n, ev.AgentName, role, act, content)
		if n > 10 {
			break
		}
	}
}
