package agentrun

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

// 回归：drainEvents/drainEventsFull 提前返回错误时，**必须**叫停这次 ADK 运行。
//
// 背景：ADK 的事件通道是无界的（生产者不阻塞），drain 提前返回后后台那次运行
// 不会被自动停掉——它会继续调模型（烧钱）并继续执行工具（有副作用）。修复取
// 的是 eino 的取消句柄（adk.WithCancel）：错误路径上在把错误返回给调用方之前
// 立即取消（CancelImmediate），成功路径不取消。
//
// 判据落在「取消是否被调用、用的什么模式」这一层（可注入接缝 newRunCancel）：
// 端到端层（agentrun 真实错误路径下后台 ADK 是否还在调模型/跑工具）在 eino
// v0.9.21 上无法稳定构造——drain 提前报错时 ADK 自身几乎同步终止，见
// TestCancelImmediateStopsRunningADKRun 对取消手段本身的验证。

// cancelProbeIn/cancelProbeOut 探针工具的入参/出参。
type cancelProbeIn struct {
	Value string `json:"value,omitempty"`
}

type cancelProbeOut struct {
	Echo string `json:"echo,omitempty"`
}

// cancelProbeModel 脚本化模型：第 failAt 次调用失败，否则返回终稿。
type cancelProbeModel struct {
	mu     sync.Mutex
	calls  int
	failAt int
	final  string
}

func (m *cancelProbeModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	m.mu.Lock()
	m.calls++
	n := m.calls
	m.mu.Unlock()
	if m.failAt > 0 && n == m.failAt {
		return nil, errors.New("cancel probe: 模型故障")
	}
	return &schema.Message{Role: schema.Assistant, Content: m.final}, nil
}

func (m *cancelProbeModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	m.mu.Lock()
	m.calls++
	n := m.calls
	m.mu.Unlock()
	if m.failAt > 0 && n == m.failAt {
		return nil, errors.New("cancel probe: 模型故障")
	}
	sr, sw := schema.Pipe[*schema.Message](1)
	sw.Send(&schema.Message{Role: schema.Assistant, Content: m.final}, nil)
	sw.Close()
	return sr, nil
}

// WithTools 满足 model.ToolCallingChatModel（P&E 的 Planner/Executor 形参类型）。
func (m *cancelProbeModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return m, nil
}

// cancelRecorder 记录取消句柄的调用情况（接缝 newRunCancel 的替换体）。
type cancelRecorder struct {
	mu    sync.Mutex
	calls [][]adk.AgentCancelOption
}

func (r *cancelRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// installCancelRecorder 装上取消记录器（测试结束自动还原）。
func installCancelRecorder(t *testing.T) *cancelRecorder {
	t.Helper()
	rec := &cancelRecorder{}
	orig := newRunCancel
	newRunCancel = func() (adk.AgentRunOption, adk.AgentCancelFunc) {
		opt, cancel := orig()
		return opt, func(opts ...adk.AgentCancelOption) (*adk.CancelHandle, bool) {
			rec.mu.Lock()
			rec.calls = append(rec.calls, opts)
			rec.mu.Unlock()
			return cancel(opts...)
		}
	}
	t.Cleanup(func() { newRunCancel = orig })
	return rec
}

// cancelModeOf 取取消选项里的取消模式。
//
// adk.AgentCancelOption 作用在 eino 未导出的 agentCancelConfig 上，外部只能
// 反射取——模式值是 adk.CancelImmediate（0）/ CancelAfterChatModel（1）/ …。
func cancelModeOf(t *testing.T, opts []adk.AgentCancelOption) adk.CancelMode {
	t.Helper()
	if len(opts) == 0 {
		t.Fatal("取消调用没带任何选项：期望 WithAgentCancelMode(adk.CancelImmediate)")
	}
	optType := reflect.TypeOf(opts[0])
	if optType.Kind() != reflect.Func || optType.NumIn() != 1 {
		t.Fatalf("取消选项类型异常：%v", optType)
	}
	cfg := reflect.New(optType.In(0).Elem())
	reflect.ValueOf(opts[0]).Call([]reflect.Value{cfg})
	field := cfg.Elem().FieldByName("Mode")
	if !field.IsValid() {
		t.Fatalf("eino 取消配置里没有 Mode 字段（库版本漂移）：%v", cfg.Elem().Type())
	}
	return adk.CancelMode(field.Int())
}

// TestRunCancelsBackgroundADKOnError Run 路径：错误返回前必须取消后台 ADK 运行。
func TestRunCancelsBackgroundADKOnError(t *testing.T) {
	rec := installCancelRecorder(t)
	m := &cancelProbeModel{failAt: 1}
	_, err := Run(context.Background(), Config{
		Name:             "cancel-probe",
		Instruction:      "inst",
		Model:            m,
		DisableStreaming: true,
	}, "go")
	if err == nil {
		t.Fatal("模型故障应当让 Run 返回错误，实际 err=nil")
	}
	if got := rec.count(); got != 1 {
		t.Fatalf("错误路径上应当取消后台 ADK 运行 1 次，实际 %d 次", got)
	}
	if mode := cancelModeOf(t, rec.calls[0]); mode != adk.CancelImmediate {
		t.Fatalf("错误路径上的取消模式应为 adk.CancelImmediate，实际 %v", mode)
	}
}

// TestRunDoesNotCancelOnSuccess Run 路径：成功不取消（迭代器已耗尽，ADK 已结束）。
func TestRunDoesNotCancelOnSuccess(t *testing.T) {
	rec := installCancelRecorder(t)
	m := &cancelProbeModel{final: "done"}
	out, err := Run(context.Background(), Config{
		Name:             "cancel-probe",
		Instruction:      "inst",
		Model:            m,
		DisableStreaming: true,
	}, "go")
	if err != nil {
		t.Fatalf("成功路径不该报错：%v", err)
	}
	if out != "done" {
		t.Fatalf("成功路径终稿应为 %q，实际 %q", "done", out)
	}
	if got := rec.count(); got != 0 {
		t.Fatalf("成功路径不应取消 ADK 运行，实际取消 %d 次", got)
	}
}

// TestPlanExecuteCancelsBackgroundADKOnError P&E 路径：错误返回前必须取消。
func TestPlanExecuteCancelsBackgroundADKOnError(t *testing.T) {
	rec := installCancelRecorder(t)
	m := &cancelProbeModel{failAt: 1}
	_, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner:  m,
		Executor: m,
	}, "goal")
	if err == nil {
		t.Fatal("规划器故障应当让 PlanAndExecute 返回错误，实际 err=nil")
	}
	if got := rec.count(); got != 1 {
		t.Fatalf("P&E 错误路径上应当取消后台 ADK 运行 1 次，实际 %d 次", got)
	}
	if mode := cancelModeOf(t, rec.calls[0]); mode != adk.CancelImmediate {
		t.Fatalf("P&E 错误路径上的取消模式应为 adk.CancelImmediate，实际 %v", mode)
	}
}

// cancelRunawayModel 第二次起的调用阻塞在流上（模拟「在飞的模型调用」），
// 解除阻塞后继续产出工具调用——用来观察取消生效后是否还发起新的模型调用/
// 执行新的工具。
type cancelRunawayModel struct {
	mu      sync.Mutex
	calls   int
	blocked chan struct{}
	release chan struct{}
	once    sync.Once
}

func (m *cancelRunawayModel) next() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return m.calls
}

func (m *cancelRunawayModel) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	n := m.next()
	if !m.waitIfBlocked(ctx, n) {
		return nil, ctx.Err()
	}
	return &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{m.toolCall(n)}}, nil
}

func (m *cancelRunawayModel) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	n := m.next()
	sr, sw := schema.Pipe[*schema.Message](1)
	go func() {
		defer sw.Close()
		if !m.waitIfBlocked(ctx, n) {
			return
		}
		sw.Send(&schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{m.toolCall(n)}}, nil)
	}()
	return sr, nil
}

// waitIfBlocked 第二次起的调用阻塞在释放信号上（=在飞的模型调用）。
// 返回 false 表示 ctx 先取消（调用被中止）。
func (m *cancelRunawayModel) waitIfBlocked(ctx context.Context, n int) bool {
	if n < 2 {
		return true
	}
	m.once.Do(func() { close(m.blocked) })
	select {
	case <-m.release:
		return true
	case <-ctx.Done():
		return false
	}
}

func (m *cancelRunawayModel) toolCall(n int) schema.ToolCall {
	return schema.ToolCall{ID: fmt.Sprintf("c%d", n), Function: schema.FunctionCall{Name: "mutate", Arguments: "{}"}}
}

// cancelRunawayTool 记录副作用次数的探针工具。
type cancelRunawayTool struct {
	calls atomic.Int32
}

func newCancelRunawayTool(t *testing.T, p *cancelRunawayTool) tool.BaseTool {
	t.Helper()
	st, err := utils.InferTool("mutate", "变更型工具", func(_ context.Context, in *cancelProbeIn) (*cancelProbeOut, error) {
		p.calls.Add(1)
		return &cancelProbeOut{Echo: "ok"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// TestCancelImmediateStopsRunningADKRun 验证修复所依赖的手段本身：叫停一次
// 正在跑的 ADK 运行（CancelImmediate）之后，它不再发起新的模型调用、不再执行
// 新的工具——即错误路径上的取消确实能把「后台继续烧钱/继续副作用」按住。
//
// 这条测的是 eino 取消机制（agentrun 侧的接线由上面三条覆盖）：模型第二次
// 调用阻塞在流上（=在飞的调用），取消后该调用被中止、运行终止；解除阻塞后
// 也不会再有第三次模型调用与第二次工具执行。
func TestCancelImmediateStopsRunningADKRun(t *testing.T) {
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseModel := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseModel()
	m := &cancelRunawayModel{blocked: make(chan struct{}), release: release}
	p := &cancelRunawayTool{}

	agent, err := adk.NewChatModelAgent(context.Background(), &adk.ChatModelAgentConfig{
		Name: "cancel-runaway", Instruction: "inst", Model: m,
		MaxIterations: 5,
		ToolsConfig: adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{
			Tools: []tool.BaseTool{newCancelRunawayTool(t, p)},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: agent, EnableStreaming: true})
	cancelOpt, cancelFn := adk.WithCancel()
	iter := runner.Query(ctx, "go", cancelOpt)

	// 等模型进入第二次（在飞）调用——此时第一次的工具已执行完。
	select {
	case <-m.blocked:
	case <-time.After(5 * time.Second):
		t.Fatal("模型没有进入第二次调用（探针失效）")
	}
	toolsBefore := p.calls.Load()
	modelsBefore := m.calls

	// 叫停：取消 + 等待运行终止（这里等的是「运行结束」，不是业务等待）。
	cancelFn(adk.WithAgentCancelMode(adk.CancelImmediate))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			ev, ok := iter.Next()
			if !ok {
				return
			}
			if ev != nil && ev.Err != nil {
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("取消后 ADK 运行没有终止（事件流未收口）")
	}

	// 解除在飞调用的阻塞：若取消没生效，ADK 会接着发第三次模型调用并再跑一次工具。
	releaseModel()
	time.Sleep(300 * time.Millisecond)

	if got := m.calls; got != modelsBefore {
		t.Fatalf("取消后不应再发起新的模型调用：取消前 %d 次，现在 %d 次", modelsBefore, got)
	}
	if got := p.calls.Load(); got != toolsBefore {
		t.Fatalf("取消后不应再执行新的工具：取消前 %d 次，现在 %d 次", toolsBefore, got)
	}
}
