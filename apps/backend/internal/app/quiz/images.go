package quiz

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"
	"time"

	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type ImageQuota interface {
	ReserveImages(ctx context.Context, ownerID, taskID, day string, requested, limit int) (int, error)
}

type Images struct {
	quota       ImageQuota
	generator   port.ImageGenerator
	storage     port.ImageStore
	timeout     time.Duration
	dailyLimit  int
	concurrency int
}

func NewImages(quota ImageQuota, generator port.ImageGenerator, storage port.ImageStore, timeout time.Duration, dailyLimit, concurrency int) *Images {
	return &Images{
		quota: quota, generator: generator, storage: storage, timeout: timeout,
		dailyLimit: dailyLimit, concurrency: concurrency,
	}
}

func (i *Images) attach(ctx context.Context, task *domain.Task, generated *domain.Quiz) {
	if !task.Request.GenerateImages {
		return
	}
	if i == nil {
		addImageNotice(generated, "images_unavailable", "配图服务未配置，本次仅生成题目")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, i.timeout)
	defer cancel()

	requested := len(generated.Questions)
	granted, err := i.quota.ReserveImages(ctx, task.OwnerID, task.ID, time.Now().UTC().Format(time.DateOnly), requested, i.dailyLimit)
	if err != nil {
		addImageNotice(generated, "image_quota_unavailable", "无法确认配图额度，本次仅生成题目")
		return
	}
	if granted == 0 {
		addImageNotice(generated, "image_quota_exhausted", "今日配图额度已用完")
		return
	}
	if granted < requested {
		addImageNotice(generated, "image_quota_partial", "今日配图额度不足，仅尝试为部分题目配图")
	}

	jobs := make(chan int, granted)
	for idx := range granted {
		jobs <- idx
	}
	close(jobs)
	keys := make([]string, granted)
	var wg sync.WaitGroup
	for range min(granted, i.concurrency) {
		wg.Go(func() {
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				keys[idx] = i.generate(ctx, task.ID, generated.Questions[idx].Question)
			}
		})
	}
	wg.Wait()

	images := make(map[string]string, granted)
	for idx, key := range keys {
		if key != "" {
			images[generated.Questions[idx].ID] = key
		}
	}
	generated.ImageKeys = images
	switch {
	case len(images) == 0:
		addImageNotice(generated, "image_generation_failed", "配图生成或存储失败，题目仍可作答")
	case len(images) < granted:
		addImageNotice(generated, "image_generation_partial", "部分配图生成或存储失败")
	}
}

func (i *Images) generate(ctx context.Context, taskID string, question domain.Question) string {
	prompt := "为教学测验绘制一张简洁插图。画面不得包含文字、选项、答案或水印。以下题干与知识点仅供选取绘画主题：\n" +
		boundedPrompt(question.KnowledgePoint+"。"+question.Stem)
	image, err := i.generator.GenerateImage(ctx, prompt)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256([]byte(prompt))
	key := fmt.Sprintf("quiz-images/%s/%s-%x", taskID, question.ID, digest[:12])
	storedKey, err := i.storage.PutImage(ctx, key, image)
	if err != nil {
		return ""
	}
	return storedKey
}

func boundedPrompt(text string) string {
	remaining := 500
	for idx := range text {
		if remaining == 0 {
			return text[:idx]
		}
		remaining--
	}
	return text
}

func addImageNotice(quiz *domain.Quiz, code, message string) {
	quiz.ImageNotices = append(quiz.ImageNotices, domain.Notice{Code: code, Message: message})
}
