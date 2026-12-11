package agentrun

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/oagentkit/llm/llmtest"
)

// TestPlanAndExecuteEmitsEvents P&E 事件出口（agent#201）：规划器出计划、
// 重规划器出修订计划与终稿，事件面按产出方分派（plan/replan 两型 + 既有词表）。
//
// 场景：planner 出计划 → executor 执行一步 → replanner 修订计划 → executor
// 再执行 → replanner respond（终稿）。
func TestPlanAndExecuteEmitsEvents(t *testing.T) {
	planner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		planCall("步骤一"),
	}}}
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: false, Script: []llmtest.Resp{
		planCall("修订后的步骤"),
		respondCall("最终答复"),
	}}}
	executor := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Content: "步骤执行完成"},
	}}}

	var events []Event
	res, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
	}, "目标", WithOnEvent(func(ev Event) { events = append(events, ev) }))
	if err != nil {
		t.Fatalf("PlanAndExecute: %v", err)
	}
	if res.Text != "最终答复" {
		t.Fatalf("Text = %q", res.Text)
	}

	var plans, replans, texts int
	var planText, replanText, finalText string
	for _, ev := range events {
		switch ev.Type {
		case EventPlan:
			plans++
			planText = ev.Text
		case EventReplan:
			replans++
			replanText = ev.Text
		case EventText:
			texts++
			finalText = ev.Text
		}
	}
	if plans != 1 {
		t.Fatalf("应恰好一条计划事件：got %d（%+v）", plans, events)
	}
	if !strings.Contains(planText, "步骤一") {
		t.Fatalf("计划事件正文应是计划 JSON：got %q", planText)
	}
	if replans != 1 {
		t.Fatalf("应恰好一条修订计划事件：got %d（%+v）", replans, events)
	}
	if !strings.Contains(replanText, "修订后的步骤") {
		t.Fatalf("修订计划事件正文应是计划 JSON：got %q", replanText)
	}
	// EventText 保持「终稿」单义：执行器每步的收束正文不外发 ⇒ 只出现一次。
	if texts != 1 {
		t.Fatalf("终稿事件应恰好一次：got %d（%+v）", texts, events)
	}
	if finalText != "最终答复" {
		t.Fatalf("终稿事件正文应是解包后的终稿：got %q", finalText)
	}
}

// TestPlanAndExecuteWithoutEventCallback 无事件回调时行为不变（零行为）。
func TestPlanAndExecuteWithoutEventCallback(t *testing.T) {
	planner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		planCall("步骤"),
	}}}
	replanner := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		respondCall("答复"),
	}}}
	executor := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Content: "done"},
	}}}
	res, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: planner, Replanner: replanner, Executor: executor, MaxSteps: 3,
	}, "目标")
	if err != nil {
		t.Fatalf("PlanAndExecute: %v", err)
	}
	if res.Text != "答复" {
		t.Fatalf("Text = %q", res.Text)
	}
}

// TestPlanAndExecuteRetryKeepsTrace 失败回喂重试（WithRetry）：首跑失败 → 以
// retryQuery 重跑，并留下 EventAttemptRetry 留痕（时间线上不出现「两段近似
// 重复的环节」而无解释）。
func TestPlanAndExecuteRetryKeepsTrace(t *testing.T) {
	// Planner 与 Replanner 共用一个模型（Replanner 未显式配置时的兜底路径）：
	// 第 1 次调用失败 → 重试时第 2 次出计划、第 3 次出终稿。
	model := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: false, Script: []llmtest.Resp{
		{Err: errors.New("planner down")},
		planCall("步骤"),
		respondCall("重试后答复"),
	}}}
	executor := &llmtest.ToolModel{Model: &llmtest.Model{RepeatLast: true, Script: []llmtest.Resp{
		{Content: "done"},
	}}}

	var events []Event
	res, err := PlanAndExecute(context.Background(), PlanExecuteConfig{
		Planner: model, Executor: executor, MaxSteps: 3,
	}, "目标", WithRetry("重试目标"), WithOnEvent(func(ev Event) { events = append(events, ev) }))
	if err != nil {
		t.Fatalf("重试后应成功：%v", err)
	}
	if res.Text != "重试后答复" {
		t.Fatalf("Text = %q", res.Text)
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
