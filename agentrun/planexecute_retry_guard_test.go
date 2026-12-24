package agentrun

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"

	"github.com/oagentkit/llm/llmtest"
)

// P&E 重试的副作用守卫（与 Run 的 runWithRetry 同机制；此前 P&E 整程重跑
// 不接 SideEffectTracker——首轮已真机生效的变更类工具随「计划重来一遍」
// 整体重放，邮件重发/部署重跑风险）。
//
// 三条路径与 runWithRetry 的守卫语义一一对应：
//  1. 首轮已调变更类工具 → 重试被挡（mutationSkipErr，无 EventAttemptRetry）；
//  2. RetryAfterMutation=true → 守卫让位，重试照跑；
//  3. NonMutatingTools 豁免集 → 判定输入校正，守卫不触发。

// newSendReportTool 变更类桩工具（send_* 命中动词表）：计数调用次数。
func newSendReportTool(t *testing.T, calls *int) tool.BaseTool {
	t.Helper()
	st, err := utils.InferTool("send_report", "投递报告（变更类）",
		func(_ context.Context, _ *sendReportIn) (*sendReportOut, error) {
			*calls++
			return &sendReportOut{Delivered: true}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return st
}

type sendReportIn struct {
	Body string `json:"body" jsonschema:"description=报告正文"`
}
type sendReportOut struct {
	Delivered bool `json:"delivered"`
}

// planExecuteMutationSetup 组装「首轮：计划 → executor 调变更类工具 → 执行完
// 成 → replanner 报错」的模型桩；重试轮 executor 脚本耗尽报错（RepeatLast=false
// 防桩被多调）。返回 replanner 桩供调用方按用例定制首轮失败形态。
func planExecuteMutationSetup(calls *int) (planner, executor *llmtest.ToolModel) {
	planner = &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		planCall("投递报告"),
	}}}
	executor = &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: false, Script: []llmtest.Resp{
		{ToolCalls: llmtest.ToolCall("send_report", `{"body":"r1"}`)},
		{Content: "报告已投递"},
	}}}
	_ = calls
	return planner, executor
}

func isMutationSkipErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "跳过重试防副作用重复")
}

// TestPlanAndExecuteRetryBlocksAfterMutation 守卫主路径：首轮已调变更类工具
// （replanner 报错触发重试）→ 整体重跑被挡，工具**不再重放**。
func TestPlanAndExecuteRetryBlocksAfterMutation(t *testing.T) {
	var calls int
	planner, executor := planExecuteMutationSetup(&calls)
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Err: errors.New("replanner down")},
	}}}

	var events []Event
	_, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
		Tools: []tool.BaseTool{newSendReportTool(t, &calls)},
	}, "目标", WithRetry("重试目标"), WithOnEvent(func(ev Event) { events = append(events, ev) }))
	if !isMutationSkipErr(err) {
		t.Fatalf("应被副作用守卫挡下：err = %v", err)
	}
	if calls != 1 {
		t.Fatalf("变更类工具应恰好执行 1 次（重试不得重放）：got %d", calls)
	}
	for _, ev := range events {
		if ev.Type == EventAttemptRetry {
			t.Fatalf("守卫挡下不得留重试痕（重试根本没跑）：%+v", events)
		}
	}
}

// TestPlanAndExecuteRetryAfterMutation lets retry through：显式声明接受重复
// 副作用后重试照跑（EventAttemptRetry 留痕）。
func TestPlanAndExecuteRetryAfterMutation(t *testing.T) {
	var calls int
	planner, executor := planExecuteMutationSetup(&calls)
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Err: errors.New("replanner down")},
	}}}

	var events []Event
	_, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
		Tools:              []tool.BaseTool{newSendReportTool(t, &calls)},
		RetryAfterMutation: true,
	}, "目标", WithRetry("重试目标"), WithOnEvent(func(ev Event) { events = append(events, ev) }))
	if isMutationSkipErr(err) {
		t.Fatalf("RetryAfterMutation=true 应放行重试：err = %v", err)
	}
	if err == nil {
		t.Fatalf("重试轮 executor 脚本耗尽应报错（防桩多调的失败形态）：err = nil")
	}
	if calls != 1 {
		t.Fatalf("重试轮 executor 直接报错（脚本耗尽），工具不应再次执行：got %d", calls)
	}
	var retries int
	for _, ev := range events {
		if ev.Type == EventAttemptRetry {
			retries++
		}
	}
	if retries != 1 {
		t.Fatalf("应恰好一条重试留痕：got %d（%+v）", retries, events)
	}
}

// TestPlanAndExecuteRetryNonMutatingExempt 豁免集校正判定输入：send_report
// 在 NonMutatingTools 表内时不计变更类，守卫不触发，重试照跑。
func TestPlanAndExecuteRetryNonMutatingExempt(t *testing.T) {
	var calls int
	planner, executor := planExecuteMutationSetup(&calls)
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Err: errors.New("replanner down")},
	}}}

	_, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
		Tools:             []tool.BaseTool{newSendReportTool(t, &calls)},
		NonMutatingTools:  map[string]bool{"send_report": true},
	}, "目标", WithRetry("重试目标"), WithOnEvent(func(Event) {}))
	if isMutationSkipErr(err) {
		t.Fatalf("豁免集内工具不应触发守卫：err = %v", err)
	}
	if err == nil {
		t.Fatalf("重试轮 executor 脚本耗尽应报错：err = nil")
	}
}

// TestPlanAndExecuteRetryRunsCleanFailure 守卫不误伤：首轮**未**调任何变更类
// 工具（planner 直接报错）→ 重试照常跑成功（既有 TestPlanAndExecuteRetryKeepsTrace
// 已覆盖成功路径，本用例钉「无工具调用 → 守卫静默」这一判定分支）。
func TestPlanAndExecuteRetryRunsCleanFailure(t *testing.T) {
	var calls int
	planner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: false, Script: []llmtest.Resp{
		{Err: errors.New("planner down")},
		planCall("步骤"),
	}}}
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		respondCall("重试后答复"),
	}}}
	executor := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Content: "done"},
	}}}

	res, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
		Tools: []tool.BaseTool{newSendReportTool(t, &calls)},
	}, "目标", WithRetry("重试目标"))
	if err != nil {
		t.Fatalf("无变更类调用时重试应放行：%v", err)
	}
	if res.Text != "重试后答复" {
		t.Fatalf("Text = %q", res.Text)
	}
	if calls != 0 {
		t.Fatalf("本场景不应触达工具：got %d", calls)
	}
}
