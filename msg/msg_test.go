// 归并规则与数据面的判据（原 goagent-runtime chat/stream_test.go 随
// ADR-0021 迁入——规则收进框架后它就是「一处实现、一处判据」的契约面：
// 规则写错一次，所有保流式的宿主一起错）。
package msg

import "testing"

// TestDeltaAggregatorMergesToolCallsByIndex 工具调用片段按 Index 归并：
// 同 Index 的参数片段按到达顺序拼接；不同 Index 是不同的调用；
// 输出顺序 = 首次出现顺序。
func TestDeltaAggregatorMergesToolCallsByIndex(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindToolCall, ToolCall: &ToolCallFragment{
		Index: 0, ID: "call-1", Name: "calc", Arguments: `{"a":`}})
	agg.Add(Delta{Kind: DeltaKindToolCall, ToolCall: &ToolCallFragment{
		Index: 1, ID: "call-2", Name: "search"}})
	agg.Add(Delta{Kind: DeltaKindToolCall, ToolCall: &ToolCallFragment{
		Index: 0, Arguments: `1}`}})

	resp := agg.Response()
	if len(resp.ToolCalls) != 2 {
		t.Fatalf("应归并出 2 次调用，got %d (%+v)", len(resp.ToolCalls), resp.ToolCalls)
	}
	first := resp.ToolCalls[0]
	if first.ID != "call-1" || first.Name != "calc" {
		t.Fatalf("第 0 次调用的 id/name 应取首个片段：got %+v", first)
	}
	if first.Arguments != `{"a":1}` {
		t.Fatalf("参数片段应按到达顺序拼接：got %q", first.Arguments)
	}
	second := resp.ToolCalls[1]
	if second.ID != "call-2" || second.Name != "search" {
		t.Fatalf("第 1 次调用应独立归并：got %+v", second)
	}
}

// TestDeltaAggregatorAccumulatesUsage usage 按增量语义累加（多次上报）。
// canonical 五字段全累加（Cached/Reasoning 不再分叉——agent#193）。
func TestDeltaAggregatorAccumulatesUsage(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindUsage, Usage: &Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}})
	agg.Add(Delta{Kind: DeltaKindUsage, Usage: &Usage{PromptTokens: 1, CachedTokens: 2, CompletionTokens: 2, ReasoningTokens: 3, TotalTokens: 3}})
	u := agg.Usage()
	if u.PromptTokens != 11 || u.CachedTokens != 2 || u.CompletionTokens != 7 || u.ReasoningTokens != 3 || u.TotalTokens != 18 {
		t.Fatalf("usage 应逐字段累加：got %+v", u)
	}
}

// TestDeltaAggregatorConcatenatesText 文本片段按到达顺序拼接（不累积重复）。
func TestDeltaAggregatorConcatenatesText(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindText, Text: "你"})
	agg.Add(Delta{Kind: DeltaKindText, Text: "好"})
	agg.Add(Delta{Kind: DeltaKindReasoning, Text: "（想）"})
	if got := agg.Text(); got != "你好（想）" {
		t.Fatalf("文本拼接: got %q", got)
	}
	if got := agg.Response().Content; got != "你好（想）" {
		t.Fatalf("Response.Content 应是拼接文本: got %q", got)
	}
}

// TestDeltaAggregatorDropsFragmentWithoutIndex Index 非法（< 0）的片段无法
// 归组 ⇒ 丢弃并记账——不猜（不塞进上一条调用），也不静默。
func TestDeltaAggregatorDropsFragmentWithoutIndex(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindToolCall, ToolCall: &ToolCallFragment{
		Index: -1, ID: "call-x", Name: "calc", Arguments: "{}"}})
	if agg.Dropped() != 1 {
		t.Fatalf("应记账 1 片丢弃，got %d", agg.Dropped())
	}
	if len(agg.Response().ToolCalls) != 0 {
		t.Fatalf("非法片段不得产生调用：got %+v", agg.Response().ToolCalls)
	}
}

// TestDeltaAggregatorZeroValueUsable 零值即可用（宿主不需要先构造任何东西）。
func TestDeltaAggregatorZeroValueUsable(t *testing.T) {
	var agg DeltaAggregator
	if resp := agg.Response(); resp.Content != "" || len(resp.ToolCalls) != 0 {
		t.Fatalf("零值应返回空响应：got %+v", resp)
	}
	if u := agg.Usage(); u.TotalTokens != 0 {
		t.Fatalf("零值 usage 应全零：got %+v", u)
	}
}

// TestDeltaKindVocabulary 词表常量（宿主按 Kind 分流 ⇒ 取值不能漂）。
func TestDeltaKindVocabulary(t *testing.T) {
	cases := map[string]string{
		DeltaKindText:      "text",
		DeltaKindReasoning: "reasoning",
		DeltaKindToolCall:  "tool_call",
		DeltaKindUsage:     "usage",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("词表漂移：got %q want %q", got, want)
		}
	}
}

// TestRoleVocabulary 角色词表常量（传输词，与主流 chat API 同形）。
func TestRoleVocabulary(t *testing.T) {
	cases := map[string]string{
		RoleSystem:    "system",
		RoleUser:      "user",
		RoleAssistant: "assistant",
		RoleTool:      "tool",
	}
	for got, want := range cases {
		if got != want {
			t.Fatalf("角色词漂移：got %q want %q", got, want)
		}
	}
}
