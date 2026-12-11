package msg

import "testing"

// TestDeltaAggregatorResponseBackfillsUsage Response() 回填已累计的计量
// （agent#202）：宿主用 Response() 这**单一出口**拼响应时不再静默丢计量
// （面板归零、预算侧少算），也不必再单独取一次 Usage 自己拼回去。
func TestDeltaAggregatorResponseBackfillsUsage(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindText, Text: "答"})
	agg.Add(Delta{Kind: DeltaKindUsage, Usage: &Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15}})
	agg.Add(Delta{Kind: DeltaKindUsage, Usage: &Usage{PromptTokens: 1, CachedTokens: 2, CompletionTokens: 2, ReasoningTokens: 3, TotalTokens: 3}})

	resp := agg.Response()
	if resp.Usage == nil {
		t.Fatal("Response().Usage 应回填已累计计量")
	}
	want := Usage{PromptTokens: 11, CachedTokens: 2, CompletionTokens: 7, ReasoningTokens: 3, TotalTokens: 18}
	if *resp.Usage != want {
		t.Fatalf("回填值应与 Usage() 累计值一致：got %+v want %+v", *resp.Usage, want)
	}
	if resp.Content != "答" {
		t.Fatalf("内容应照常：got %q", resp.Content)
	}
}

// TestDeltaAggregatorResponseUsageNilWhenNotReported 未上报 usage 时保持 nil
// （Response.Usage 的契约：nil = 未上报）——对未上报的调用方行为逐字不变。
func TestDeltaAggregatorResponseUsageNilWhenNotReported(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindText, Text: "答"})
	if resp := agg.Response(); resp.Usage != nil {
		t.Fatalf("未上报 usage 时应为 nil：got %+v", resp.Usage)
	}
}

// TestDeltaAggregatorResponseUsageZeroReported 上报了零用量 ⇒ 仍回填
// （「上报了零」与「没上报」是两件事：判据是收到过 usage 片段，不是累计值非零）。
func TestDeltaAggregatorResponseUsageZeroReported(t *testing.T) {
	agg := &DeltaAggregator{}
	agg.Add(Delta{Kind: DeltaKindUsage, Usage: &Usage{}})
	resp := agg.Response()
	if resp.Usage == nil {
		t.Fatal("上报了零用量应回填（非 nil）")
	}
	if *resp.Usage != (Usage{}) {
		t.Fatalf("回填值应是零值：got %+v", *resp.Usage)
	}
}
