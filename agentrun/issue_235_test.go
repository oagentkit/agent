package agentrun

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"

	"github.com/oagentkit/llm"
	"github.com/oagentkit/llm/port"
)

// retryScriptModel：第 failAt 次 Stream 在吐一片后续处错误（mid-stream 失败），
// 其余调用正常返回 final。用于验证 ADK ModelRetryConfig/ModelFailoverConfig
// 在 agentrun 流式路径上的恢复与 EventAttemptRetry 观测对齐（agent#235）。
type retryScriptModel struct {
	mu      sync.Mutex
	calls   int
	failAt  int
	final   string
	failBar bool // false=mid-stream error；true=Stream() 直接报错
	// usage 非 nil 时给成功尝试的流式消息附 ResponseMeta（agent#248 用例用：
	// OnUsage 由收流后的 ResponseMeta 提取，需要成功轮带用量元数据）。
	usage *schema.TokenUsage
}

func (m *retryScriptModel) next() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.calls
}

func (m *retryScriptModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	n := m.next()
	if n == m.failAt {
		return nil, errors.New("script: generate boom")
	}
	return &schema.Message{Role: schema.Assistant, Content: m.final}, nil
}

func (m *retryScriptModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	n := m.next()
	if n == m.failAt && m.failBar {
		return nil, errors.New("script: stream build boom")
	}
	sr, sw := schema.Pipe[*schema.Message](2)
	go func() {
		defer sw.Close()
		if n == m.failAt {
			// mid-stream：先送达一片残缺内容，再以错误收流
			if closed := sw.Send(&schema.Message{Role: schema.Assistant, Content: "partial"}, nil); closed {
				return
			}
			sw.Send(nil, errors.New("script: mid-stream boom"))
			return
		}
		msg := &schema.Message{Role: schema.Assistant, Content: m.final}
		if m.usage != nil {
			msg.ResponseMeta = &schema.ResponseMeta{FinishReason: "stop", Usage: m.usage}
		}
		sw.Send(msg, nil)
	}()
	return sr, nil
}

func TestConfigValidate_ModelRetryConfig_RejectsDoubleLayer(t *testing.T) {
	base := &retryScriptModel{final: "ok"}
	decorated := llm.WithRateLimitRetry(base)
	cfg := Config{
		Instruction:      "x",
		Model:            decorated,
		ModelRetryConfig: &adk.ModelRetryConfig{MaxRetries: 1},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("期望 ModelRetryConfig + llm RateLimitRetryModel 双层重试被 Validate 拒绝，得到 nil")
	}
	if !strings.Contains(err.Error(), "只能选其一") {
		t.Fatalf("错误文案未点明门控：%v", err)
	}
}

func TestConfigValidate_ModelFailoverConfig_RejectsDoubleLayer(t *testing.T) {
	base := &retryScriptModel{final: "ok"}
	decorated := llm.NewFailoverModel(llm.ChainLink{Model: base, Name: "a"})
	cfg := Config{
		Instruction: "x",
		Model:       decorated,
		ModelFailoverConfig: &adk.ModelFailoverConfig[*schema.Message]{
			MaxRetries:     1,
			ShouldFailover: func(context.Context, *schema.Message, error) bool { return true },
			GetFailoverModel: func(context.Context, *adk.FailoverContext[*schema.Message]) (model.BaseModel[*schema.Message], []*schema.Message, error) {
				return base, nil, nil
			},
		},
	}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("期望 ModelFailoverConfig + llm FailoverModel 双层切换被 Validate 拒绝，得到 nil")
	}
	if !strings.Contains(err.Error(), "只能选其一") {
		t.Fatalf("错误文案未点明门控：%v", err)
	}
}

func TestConfigValidate_ModelFailoverConfig_RequiredCallbacks(t *testing.T) {
	cfg := Config{Instruction: "x", Model: &retryScriptModel{}, ModelFailoverConfig: &adk.ModelFailoverConfig[*schema.Message]{MaxRetries: 1}}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "ShouldFailover") {
		t.Fatalf("缺 ShouldFailover 应构造期拒绝，得到 %v", err)
	}
	cfg.ModelFailoverConfig.ShouldFailover = func(context.Context, *schema.Message, error) bool { return true }
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "GetFailoverModel") {
		t.Fatalf("缺 GetFailoverModel 应构造期拒绝，得到 %v", err)
	}
}

// TestRun_ModelRetryConfig_midStreamRecovery：首轮流中失败 → ADK 重试一轮成功；
// 观测面收到 EventAttemptRetry（与既有整程重试事件同词表），终稿为成功内容。
func TestRun_ModelRetryConfig_midStreamRecovery(t *testing.T) {
	m := &retryScriptModel{failAt: 1, final: "recovered"}
	var mu sync.Mutex
	var events []Event
	_, err := Run(context.Background(), Config{
		Name:        "retry-midstream",
		Instruction: "test",
		Model:       m,
		ModelRetryConfig: &adk.ModelRetryConfig{
			MaxRetries: 1,
			ShouldRetry: func(_ context.Context, rc *adk.RetryContext) *adk.RetryDecision {
				if rc.Err != nil {
					return &adk.RetryDecision{Retry: true, Backoff: time.Millisecond}
				}
				return nil
			},
		},
	}, "hi", WithOnEvent(func(e Event) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
	}))
	if err != nil {
		t.Fatalf("mid-stream 失败应被 ModelRetryConfig 恢复，得到错误：%v", err)
	}
	sawRetry := false
	for _, e := range events {
		if e.Type == EventAttemptRetry {
			sawRetry = true
		}
	}
	if !sawRetry {
		t.Fatalf("未收到 EventAttemptRetry 观测事件：%+v", events)
	}
	if m.calls != 2 {
		t.Fatalf("期望两次模型调用（首轮失败+重试），实际 %d", m.calls)
	}
}

// TestRun_ModelFailoverConfig_midStreamRecovery：主模型中流失败 → 切备模型成功。
func TestRun_ModelFailoverConfig_midStreamRecovery(t *testing.T) {
	primary := &retryScriptModel{failAt: 1, final: "primary-ok"}
	backup := &retryScriptModel{final: "backup-ok"}
	var events []Event
	out, err := Run(context.Background(), Config{
		Name:        "failover-midstream",
		Instruction: "test",
		Model:       primary,
		ModelFailoverConfig: &adk.ModelFailoverConfig[*schema.Message]{
			MaxRetries:     1,
			ShouldFailover: func(_ context.Context, _ *schema.Message, err error) bool { return err != nil },
			GetFailoverModel: func(_ context.Context, _ *adk.FailoverContext[*schema.Message]) (model.BaseModel[*schema.Message], []*schema.Message, error) {
				return backup, nil, nil
			},
		},
	}, "hi", WithOnEvent(func(e Event) { events = append(events, e) }))
	if err != nil {
		t.Fatalf("mid-stream 失败应被 ModelFailoverConfig 切换到备模型，得到错误：%v", err)
	}
	if out != "backup-ok" {
		t.Fatalf("终稿应来自备模型 backup-ok，实际 %q", out)
	}
	sawRetry := false
	for _, e := range events {
		if e.Type == EventAttemptRetry {
			sawRetry = true
		}
	}
	if !sawRetry {
		t.Fatalf("未收到 EventAttemptRetry 观测事件：%+v", events)
	}
	if primary.calls != 1 || backup.calls != 1 {
		t.Fatalf("期望 主1/备1 次调用，实际 主%d/备%d", primary.calls, backup.calls)
	}
}

// TestRun_ModelRetryConfig_midStreamRecovery_WithOnUsage：agent#248——Config.OnUsage
// 与 ModelRetryConfig 同时启用时，首轮 mid-stream 失败的残缺尝试在 streamDeltas
// 以 *adk.WillRetryError 收口并返回 (nil, nil)；handle 必须在该路径上跳过本次
// 尝试（先判 full == nil 再解引用 ResponseMeta），否则 nil 指针 panic 击穿整 Run。
// 恢复后终稿来自重试轮，OnUsage 只在成功轮按 ResponseMeta 回调一次。
func TestRun_ModelRetryConfig_midStreamRecovery_WithOnUsage(t *testing.T) {
	m := &retryScriptModel{failAt: 1, final: "recovered", usage: &schema.TokenUsage{
		PromptTokens: 3, CompletionTokens: 4, TotalTokens: 7,
	}}
	var mu sync.Mutex
	var usages []Usage
	out, err := Run(context.Background(), Config{
		Name:        "retry-midstream-onusage",
		Instruction: "test",
		Model:       m,
		ModelRetryConfig: &adk.ModelRetryConfig{
			MaxRetries: 1,
			ShouldRetry: func(_ context.Context, rc *adk.RetryContext) *adk.RetryDecision {
				if rc.Err != nil {
					return &adk.RetryDecision{Retry: true, Backoff: time.Millisecond}
				}
				return nil
			},
		},
		OnUsage: func(_ context.Context, u Usage) {
			mu.Lock()
			usages = append(usages, u)
			mu.Unlock()
		},
	}, "hi")
	if err != nil {
		t.Fatalf("mid-stream 失败应被 ModelRetryConfig 恢复，得到错误：%v", err)
	}
	if out != "recovered" {
		t.Fatalf("终稿应来自重试轮 recovered，实际 %q", out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(usages) != 1 {
		t.Fatalf("残缺尝试不应触发 OnUsage，仅成功轮回调一次：got %d %+v", len(usages), usages)
	}
	if usages[0].TotalTokens != 7 || usages[0].FinishReason != "stop" {
		t.Fatalf("OnUsage 应带成功轮 ResponseMeta 的用量与收尾原因：%+v", usages[0])
	}
}

// TestRun_ModelFailoverConfig_midStreamRecovery_WithOnUsage：agent#248——同一路径
// 在切备模型（ModelFailoverConfig）下也不得 panic（主模型 mid-stream 失败的残缺
// 尝试被丢弃，备模型成功轮的用量正常回调）。
func TestRun_ModelFailoverConfig_midStreamRecovery_WithOnUsage(t *testing.T) {
	primary := &retryScriptModel{failAt: 1, final: "primary-ok"}
	backup := &retryScriptModel{final: "backup-ok", usage: &schema.TokenUsage{
		PromptTokens: 5, CompletionTokens: 6, TotalTokens: 11,
	}}
	var mu sync.Mutex
	var usages []Usage
	out, err := Run(context.Background(), Config{
		Name:        "failover-midstream-onusage",
		Instruction: "test",
		Model:       primary,
		ModelFailoverConfig: &adk.ModelFailoverConfig[*schema.Message]{
			MaxRetries:     1,
			ShouldFailover: func(_ context.Context, _ *schema.Message, err error) bool { return err != nil },
			GetFailoverModel: func(_ context.Context, _ *adk.FailoverContext[*schema.Message]) (model.BaseModel[*schema.Message], []*schema.Message, error) {
				return backup, nil, nil
			},
		},
		OnUsage: func(_ context.Context, u Usage) {
			mu.Lock()
			usages = append(usages, u)
			mu.Unlock()
		},
	}, "hi")
	if err != nil {
		t.Fatalf("mid-stream 失败应被 ModelFailoverConfig 切到备模型，得到错误：%v", err)
	}
	if out != "backup-ok" {
		t.Fatalf("终稿应来自备模型 backup-ok，实际 %q", out)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(usages) != 1 {
		t.Fatalf("残缺尝试不应触发 OnUsage，仅备模型成功轮回调一次：got %d %+v", len(usages), usages)
	}
	if usages[0].TotalTokens != 11 {
		t.Fatalf("OnUsage 应带备模型成功轮的用量：%+v", usages[0])
	}
}

// TestNewModelRetryBackoffFunc：port.BackoffCurve 平移口径（attempt 1 基）。
func TestNewModelRetryBackoffFunc(t *testing.T) {
	curve := port.BackoffCurve{Base: 2 * time.Second, Ceil: 32 * time.Second}
	fn := NewModelRetryBackoffFunc(curve)
	for _, attempt := range []int{1, 2, 3, 10} {
		if got, want := fn(context.Background(), attempt), curve.Delay(attempt); got != want {
			t.Fatalf("attempt=%d: got %v want %v", attempt, got, want)
		}
	}
}
