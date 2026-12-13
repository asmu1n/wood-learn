package pool

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

var ErrPoolStopped = errors.New("pool has stopped accepting tasks")

type Task[T any] struct {
	ID    string
	Index int
	Func  func(ctx context.Context) (T, error)
}

type Result[T any] struct {
	ID    string
	Value *T
	Error error
}

type Pool[T any] struct {
	taskChan chan Task[T]

	wg       sync.WaitGroup
	stopOnce sync.Once

	submitMu sync.Mutex
	stopped  bool

	resultsMu sync.Mutex
	results   []Result[T]
}

func NewPool[T any](ctx context.Context, workerCount, queueSize int) *Pool[T] {
	if workerCount <= 0 {
		workerCount = 1
	}
	if queueSize <= 0 {
		queueSize = 1
	}
	if ctx == nil {
		ctx = context.Background()
	}

	p := &Pool[T]{
		taskChan: make(chan Task[T], queueSize),
		results:  make([]Result[T], 0, workerCount+queueSize),
	}
	for i := 0; i < workerCount; i++ {
		p.wg.Go(func() {
			p.worker(ctx)
		})
	}
	return p
}

// AddTask 向仍在接收任务的池提交任务。
// 任务队列满时，阻塞等待空位。
func (p *Pool[T]) AddTask(id string, fn func(ctx context.Context) (T, error)) error {
	// 串行分配提交序号，并防止发送期间关闭通道。
	p.submitMu.Lock()
	defer p.submitMu.Unlock()

	if p.stopped {
		return ErrPoolStopped
	}
	p.resultsMu.Lock()
	// 取当前切片长度作为结果索引，并追加占位符供工作协程写回。
	index := len(p.results)
	p.results = append(p.results, Result[T]{})
	p.resultsMu.Unlock()

	// 队列满时，工作协程 仍需获取 resultsMu 写回结果。
	p.taskChan <- Task[T]{ID: id, Func: fn, Index: index}
	return nil
}

// Stop 停止接收新任务，并等待所有已提交的任务结束。
// 停止时保留任务的上下文，单个任务失败后其余任务继续执行。
func (p *Pool[T]) Stop() {
	p.stopOnce.Do(func() {
		// 更新提交锁，防止新的任务被提交
		p.submitMu.Lock()
		p.stopped = true
		close(p.taskChan)
		p.submitMu.Unlock()

		p.wg.Wait()
	})
}

// CollectResults 等待所有已提交的任务结束，按提交顺序返回结果的副本。
func (p *Pool[T]) CollectResults() []Result[T] {
	// 阻塞等待所有工作协程 完成任务，确保结果切片完整
	p.Stop()

	// 上锁保护结果切片，避免在收集结果时被其他 goroutine 修改
	p.resultsMu.Lock()
	defer p.resultsMu.Unlock()

	results := make([]Result[T], len(p.results))
	copy(results, p.results)
	return results
}

// GetResults 等待所有任务结束，按提交顺序通过通道发送结果，发完后关闭通道。
func (p *Pool[T]) GetResults() <-chan Result[T] {
	results := p.CollectResults()
	resultCh := make(chan Result[T], len(results))
	go func() {
		defer close(resultCh)
		for _, result := range results {
			resultCh <- result
		}
	}()
	return resultCh
}

func (p *Pool[T]) worker(ctx context.Context) {
	for task := range p.taskChan {
		result := runTask(ctx, task)

		p.resultsMu.Lock()
		p.results[task.Index] = result
		p.resultsMu.Unlock()
	}
}

func runTask[T any](ctx context.Context, task Task[T]) (result Result[T]) {
	result.ID = task.ID
	defer func() {
		if recovered := recover(); recovered != nil {
			result.Value = nil
			result.Error = fmt.Errorf("panic: %v", recovered)
		}
	}()

	value, err := task.Func(ctx)
	result.Value = &value
	result.Error = err
	return result
}
