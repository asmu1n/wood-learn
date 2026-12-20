package pool

import (
	"context"
	"sync"
	"time"
)

// RunPolling 有空位时串行领取任务，并发执行。claim 返回 nil 表示暂时没有任务。
// 任务完成会提前唤醒轮询；ctx 取消后等待所有已领取的任务退出。
func RunPolling[T any](ctx context.Context, concurrency int, idle time.Duration,
	claim func(context.Context) (*T, error), process func(context.Context, *T) error,
	onError func(context.Context, error),
) {
	if concurrency < 1 || idle <= 0 {
		panic("pool: polling requires positive concurrency and idle interval")
	}

	// 每个在途任务只发送一次，调度器停机后也能发送并退出。
	done := make(chan error, concurrency)
	var workers sync.WaitGroup
	defer workers.Wait()

	active := 0
	for ctx.Err() == nil {
		var poll <-chan time.Time
		// 有空余槽位可以执行任务
		if active < concurrency {
			task, err := claim(ctx)
			switch {
			case err != nil:
				onError(ctx, err)
			case task != nil:
				active++
				workers.Go(func() {
					done <- process(ctx, task)
				})
				continue
			}
			poll = time.After(idle)
		}
		// 多路判断
		// 1. 检测 context 是否已取消
		// 2. 等待轮询间隔到期
		// 3. 处理已完成的任务，并更新活跃计数
		select {
		case <-ctx.Done():
			return
		case <-poll:
		case err := <-done:
			active--
			if err != nil {
				onError(ctx, err)
			}
		}
	}
}
