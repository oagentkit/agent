package router

import (
	"context"
	"testing"
)

// Config.DecisionFace 为 typed-nil（接口非 nil、持有 nil 指针）时应与未配置
// 同口径：不进入决策面分支，回落 LLM 面，不得在 Classify 上 nil 解引用 panic。
func TestRouterIgnoresTypedNilDecisionFace(t *testing.T) {
	var face *stubDecisionFace
	r, _, observed, _ := newDecisionRouter(t, face, 0, false)
	d, err := r.Classify(context.Background(), "hello")
	if err != nil {
		t.Fatalf("typed-nil 决策面应回落 LLM 面成功：%v", err)
	}
	if d.Source != SourceLLM {
		t.Fatalf("结果应来自 LLM 面，实得 Source=%v", d.Source)
	}
	if len(*observed) != 0 {
		t.Fatalf("typed-nil 决策面不应触发观察回调：%+v", *observed)
	}
}
