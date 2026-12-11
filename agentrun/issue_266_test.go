package agentrun

import (
	"context"
	"sync"
	"testing"

	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components"
	"github.com/cloudwego/eino/components/tool"

	"github.com/oagentkit/llm"
)

// llm#266：agentrun 的 Config.OnUsage 与 llm.NewUsageHandler 记的是**同一笔**
// 用量——两个出口同时装配即双计（token 账单翻倍，且无任何运行期信号）。
//
// llm 侧已把 Client 私有的防重标记泛化为导出原语 llm.SkipCallbacksUsage
//（llm v0.27.3 起）；本包（agent 侧消费方）在**流式路径**且 Config.OnUsage
// 非空时于 run ctx 打这同一枚标记 ⇒ callbacks 侧认标跳过 ⇒ 同一笔只记一次。
//
// 两条用例：
// ① 流式 + 双挂 ⇒ agentrun 侧记 2 轮、callbacks 侧记 0 条（同一次物理调用只记一次）；
// ② 非流式 + 双挂 ⇒ agentrun 侧记 0 轮（OnUsage 是流式专用）、callbacks 侧
//    **照常记**——② 是①的**正对照**：它证明 handler 在本链路里真的会触发
//    （否则①的「0 条」是空断言、什么都证明不了），同时钉住「非流式不得打标」
//    （打标会让 token 看板在非流式路径静默失明）。

// usageSink 线程安全的用量收集器——callbacks 侧流式收场在 goroutine 里触发
// （llm v0.27.3 的 OnEndWithStreamOutput 分支异步排空副本流），裸 slice 会被
// -race 判红。
type usageSink struct {
	mu   sync.Mutex
	recs []llm.UsageRecord
}

func (s *usageSink) sink(r llm.UsageRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recs = append(s.recs, r)
}

func (s *usageSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recs)
}

// usageHandlerCtx 把 llm.NewUsageHandler 挂进 ctx（eino 的 ctx 级 callbacks
// 注册面）——宿主把 handler 与 agentrun 的 Config.OnUsage 同时装配时的真实形态。
func usageHandlerCtx(ctx context.Context, s *usageSink) context.Context {
	return callbacks.InitCallbacks(ctx,
		&callbacks.RunInfo{Type: "OpenAI", Component: components.ComponentOfChatModel},
		llm.NewUsageHandler(s.sink))
}

// TestRunStreamingUsageNoDoubleCount 双挂场景不双计（llm#266 验收判据）：
// 流式路径上 agentrun 的 OnUsage 与 callbacks 侧的 handler 记同一笔——
// agentrun 侧记满每一轮，callbacks 侧必须一条都不记。
func TestRunStreamingUsageNoDoubleCount(t *testing.T) {
	_, cm := newMockOpenAI(t,
		mockResponse{reasoning: "想一想", toolCall: &mockToolCall{id: "c1", name: "echo", arguments: `{"text":"hi"}`}},
		mockResponse{content: "结论"},
	)
	var sink usageSink
	var agentrunRecs []Usage
	ctx := usageHandlerCtx(context.Background(), &sink)

	out, err := Run(ctx, Config{
		Name: "test", Instruction: "inst", Model: cm,
		Tools:   []tool.BaseTool{newEchoTool(t)},
		OnUsage: func(_ context.Context, u Usage) { agentrunRecs = append(agentrunRecs, u) },
	}, "问", WithOnEvent(func(Event) {}))
	if err != nil {
		t.Fatal(err)
	}
	if out != "结论" {
		t.Fatalf("out = %q", out)
	}
	if len(agentrunRecs) != 2 {
		t.Fatalf("agentrun 侧应记 2 轮用量（两轮各一次）: got %d: %+v", len(agentrunRecs), agentrunRecs)
	}
	if n := sink.count(); n != 0 {
		t.Fatalf("双挂场景 callbacks 侧不得再记同一笔（会双计）: got %d: %+v", n, sink.recs)
	}
}

// TestRunNonStreamingUsageNotSuppressed 非流式路径**不得**打标（llm#266）：
// Config.OnUsage 按 godoc 是流式专用，非流式路径上本包不记账 ⇒ callbacks 侧
// 必须照常产出记录。若这里也打标，非流式路径的用量会被静默吞掉（token 看板失明）。
//
// 这条同时是 TestRunStreamingUsageNoDoubleCount 的**正对照**：它证明 handler
// 在本链路里确实会触发——否则「callbacks 侧 0 条」是空断言。
func TestRunNonStreamingUsageNotSuppressed(t *testing.T) {
	_, cm := newMockOpenAI(t,
		mockResponse{reasoning: "想一想", toolCall: &mockToolCall{id: "c1", name: "echo", arguments: `{"text":"hi"}`}},
		mockResponse{content: "结论"},
	)
	var sink usageSink
	var agentrunRecs []Usage
	ctx := usageHandlerCtx(context.Background(), &sink)

	out, err := Run(ctx, Config{
		Name: "test", Instruction: "inst", Model: cm,
		Tools:            []tool.BaseTool{newEchoTool(t)},
		DisableStreaming: true,
		OnUsage:          func(_ context.Context, u Usage) { agentrunRecs = append(agentrunRecs, u) },
	}, "问", WithOnEvent(func(Event) {}))
	if err != nil {
		t.Fatal(err)
	}
	if out != "结论" {
		t.Fatalf("out = %q", out)
	}
	if len(agentrunRecs) != 0 {
		t.Fatalf("非流式路径 OnUsage 不触发（流式专用）: got %d: %+v", len(agentrunRecs), agentrunRecs)
	}
	if n := sink.count(); n == 0 {
		t.Fatal("非流式路径不得打标——callbacks 侧应照常记（0 条说明 handler 根本没触发，" +
			"则流式用例的「0 条」是空断言、证明不了防重真的生效）")
	}
}
