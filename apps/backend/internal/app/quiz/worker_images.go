package quiz

import (
	"context"
	"time"
	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/pool"
)

type ImageOptions struct {
	Timeout     time.Duration
	DailyLimit  int
	Concurrency int
}

// generateImages 按预留额度并发配图，返回题目 ID 对应的对象键和配图提示。
func (w *Worker) generateImages(ctx context.Context, ownerID, taskID string, questions []domain.GradedQuestion) (map[string]string, []domain.Notice) {
	ctx, cancel := context.WithTimeout(ctx, w.imageOpts.Timeout)
	defer cancel()

	requested := len(questions)
	// 配额检查，建立执行记录
	granted, err := w.imageQuota.ReserveImages(ctx, ownerID, taskID, time.Now().UTC().Format(time.DateOnly), requested, w.imageOpts.DailyLimit)
	if err != nil {
		return nil, []domain.Notice{{Code: "image_quota_unavailable", Message: "无法确认配图额度，本次仅生成题目"}}
	}
	if granted == 0 {
		return nil, []domain.Notice{{Code: "image_quota_exhausted", Message: "今日配图额度已用完"}}
	}
	var notices []domain.Notice
	if granted < requested {
		notices = append(notices, domain.Notice{Code: "image_quota_partial", Message: "今日配图额度不足，仅尝试为部分题目配图"})
	}

	p := pool.NewPool[string](ctx, min(granted, w.imageOpts.Concurrency), granted)

	for _, item := range questions[:granted] {
		p.AddTask(item.ID, func(ctx context.Context) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return w.flow.GenerateImage(ctx, taskID, item.Question)
		})
	}

	images := make(map[string]string, granted)
	for _, res := range p.CollectResults() {
		if res.Error != nil || res.Value == nil || *res.Value == "" {
			continue
		}
		images[res.ID] = *res.Value
	}

	switch {
	case len(images) == 0:
		notices = append(notices, domain.Notice{Code: "image_generation_failed", Message: "配图生成或存储失败，题目仍可作答"})
	case len(images) < granted:
		notices = append(notices, domain.Notice{Code: "image_generation_partial", Message: "部分配图生成或存储失败"})
	}
	return images, notices
}
