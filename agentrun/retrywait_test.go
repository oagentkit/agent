package agentrun

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestWaitCtxReturnsOnCancel ctx 取消即刻返回（agent#204）：计时器随取消释放，
// 不滞留到自然触发——重试等待经 SelectRetryDelay + Retry-After 采信可到分钟级，
// 高并发取消场景下滞留 timer 堆积。
func TestWaitCtxReturnsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err := waitCtx(ctx, time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("应返回 ctx 取消错误：got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("取消后应即刻返回，实际等了 %v", elapsed)
	}
}

// TestWaitCtxWaitsFullDelay 正常路径：等满时长才返回（延迟语义逐字不变）。
func TestWaitCtxWaitsFullDelay(t *testing.T) {
	start := time.Now()
	if err := waitCtx(context.Background(), 30*time.Millisecond); err != nil {
		t.Fatalf("不应报错：%v", err)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Fatalf("应等满时长，实际 %v", elapsed)
	}
}

// TestWaitCtxZeroDelay 零时长：立即返回（ctx 未取消时）。
func TestWaitCtxZeroDelay(t *testing.T) {
	if err := waitCtx(context.Background(), 0); err != nil {
		t.Fatalf("零时长不应报错：%v", err)
	}
}
