package blackboard

import (
	"context"
	"errors"
	"testing"
)

// TestConveneStopsOnContextCancel ctx 取消即收场（agent#203）：取消后不再调用
// 专家——不烧满 MaxRounds 与全部专家调用。
func TestConveneStopsOnContextCancel(t *testing.T) {
	b := NewBoard()
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	sp := Specialist{Name: "worker", Act: func(ctx context.Context, b *Board, since int64) (bool, error) {
		calls++
		cancel() // 取消发生在专家之间（Act 不必自己尊重 ctx）
		return true, nil
	}}
	_, err := Convene(ctx, b, []Specialist{sp}, &ConveneOptions{MaxRounds: 5})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回 ctx 取消错误：got %v", err)
	}
	if calls != 1 {
		t.Fatalf("取消后不应再调用专家：calls=%d", calls)
	}
}

// TestConveneCanceledBeforeStart 进入即取消 ⇒ 一位专家都不调用。
func TestConveneCanceledBeforeStart(t *testing.T) {
	b := NewBoard()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	sp := Specialist{Name: "worker", Act: func(ctx context.Context, b *Board, since int64) (bool, error) {
		calls++
		return true, nil
	}}
	_, err := Convene(ctx, b, []Specialist{sp}, &ConveneOptions{MaxRounds: 5})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回 ctx 取消错误：got %v", err)
	}
	if calls != 0 {
		t.Fatalf("取消后不应调用专家：calls=%d", calls)
	}
}
