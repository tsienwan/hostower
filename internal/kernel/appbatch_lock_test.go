package kernel

import (
	"context"
	"testing"
	"testing/synctest"
)

func TestAppBatchWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := &Kernel{appRuns: map[string]chan struct{}{}}
		ctx, cancel := context.WithCancel(context.Background())
		release := k.acquireAppHost(ctx, "web-1")
		release()
		next := k.acquireAppHost(ctx, "web-1")
		release() // 重复释放旧任务不能解开新任务的锁
		defer next()
		waiter := make(chan func(), 1)
		go func() { waiter <- k.acquireAppHost(ctx, "web-1") }()
		synctest.Wait()
		if len(waiter) != 0 {
			t.Fatal("同主机应排队")
		}
		// 另一主机可并行，取消排队者不会提前释放持有者的锁。
		k.acquireAppHost(ctx, "web-2")()
		cancel()
		if lock := <-waiter; lock != nil || len(k.appRuns) != 1 {
			t.Fatal("取消后仍取得了执行机会或影响其他请求")
		}
	})
}
