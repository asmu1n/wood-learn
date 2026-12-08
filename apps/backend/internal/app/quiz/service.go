package quiz

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	knowledgedomain "wood-learn/backend/internal/module/knowledge"
	domain "wood-learn/backend/internal/module/quiz"
	userdomain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
	"wood-learn/backend/internal/port"
)

type DocumentReadiness interface {
	RequireReadyDocument(ctx context.Context, ownerID, id string) error
}

type Service struct {
	repo      domain.Repository
	storage   port.ImageStore
	tx        port.TxManager
	owners    userdomain.OwnerLocker
	documents DocumentReadiness
	wake      func(context.Context)
}

func NewService(repo domain.Repository, storage port.ImageStore, tx port.TxManager, owners userdomain.OwnerLocker,
	documents DocumentReadiness, wake func(context.Context),
) *Service {
	return &Service{repo: repo, storage: storage, tx: tx, owners: owners, documents: documents, wake: wake}
}

type PublicQuestion struct {
	domain.Question
	ImageURL string `json:"imageUrl,omitempty"`
}

type PublicQuiz struct {
	QuizID          string                  `json:"quizId"`
	Title           string                  `json:"title"`
	Summary         string                  `json:"summary"`
	Questions       []PublicQuestion        `json:"questions"`
	Sources         []domain.Source         `json:"sources,omitempty"`
	WebNotices      []domain.Notice         `json:"webNotices,omitempty"`
	KnowledgeSource *knowledgedomain.Source `json:"knowledgeSource,omitempty"`
	ImageNotices    []domain.Notice         `json:"imageNotices,omitempty"`
}

type TaskStatus struct {
	TaskID string        `json:"taskId"`
	Status domain.Status `json:"status"`
	Result *PublicQuiz   `json:"result,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type ScoreResult struct {
	SubmissionID     string    `json:"submissionId"`
	QuizID           string    `json:"quizId"`
	ExperienceGained int       `json:"experienceGained"`
	CreatedAt        time.Time `json:"createdAt"`
	domain.Score
}

type ReportStatus struct {
	ScoreResult
	Status   domain.Status    `json:"status"`
	Feedback *domain.Feedback `json:"feedback,omitempty"`
	Error    string           `json:"error,omitempty"`
}

type SubmissionDetail struct {
	Topic             string        `json:"topic"`
	Quiz              *PublicQuiz   `json:"quiz"`
	Report            *ReportStatus `json:"report"`
	AverageDurationMS *int64        `json:"averageDurationMs,omitempty"`
}

// CreateTask 保存待出题任务，提交后唤醒后台 worker。
// 引用文档时持有用户行锁，直到文档检查和任务保存完成。
func (s *Service) CreateTask(ctx context.Context, ownerID string, req domain.Request) (string, error) {
	req.Topic = strings.TrimSpace(req.Topic)
	if req.Topic == "" || utf8.RuneCountInString(req.Topic) > 2000 {
		return "", invalid("topic 必须包含 1 至 2000 个字符")
	}
	if req.QuestionCount < 3 || req.QuestionCount > 10 {
		return "", invalid("questionCount 必须介于 3 和 10 之间")
	}
	if req.Difficulty == "" {
		req.Difficulty = "mixed"
	}
	if req.Difficulty != "mixed" && !validDifficulty(req.Difficulty) {
		return "", invalid("difficulty 必须为 easy、medium、hard 或 mixed")
	}
	if len(req.SourceURLs) > domain.MaxSourceURLs {
		return "", invalid("sourceUrls 最多支持 3 个链接")
	}
	urls := make([]string, 0, len(req.SourceURLs))
	for _, raw := range req.SourceURLs {
		normalized, err := domain.NormalizeSourceURL(raw)
		if err != nil {
			return "", invalid(err.Error())
		}
		if !slices.Contains(urls, normalized) {
			urls = append(urls, normalized)
		}
	}
	req.SourceURLs = urls
	if req.DocumentID != "" {
		id, err := uuid.Parse(req.DocumentID)
		if len(req.DocumentID) != 36 || err != nil || id == uuid.Nil {
			return "", invalid("documentId 必须是有效 UUID")
		}
		req.DocumentID = id.String()
	}
	var id string
	err := s.tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
		if req.DocumentID != "" {
			if err := s.owners.LockOwner(ctx, ownerID); err != nil {
				return err
			}
			if err := s.documents.RequireReadyDocument(ctx, ownerID, req.DocumentID); err != nil {
				return err
			}
		}
		var err error
		id, err = s.repo.CreateTask(ctx, ownerID, req)
		if err != nil {
			return err
		}
		s.tx.AfterCommit(ctx, s.wake)
		return nil
	})
	switch {
	case errors.Is(err, knowledgedomain.ErrDocumentMissing):
		return "", response.NewBizError(response.NotFound)
	case errors.Is(err, knowledgedomain.ErrDocumentNotReady):
		return "", response.NewBizErrorWithDetail(response.Conflict, "文档尚未就绪")
	case err != nil:
		return "", err
	default:
		return id, nil
	}
}

func (s *Service) Task(ctx context.Context, ownerID, id string) (*TaskStatus, error) {
	task, err := s.repo.OwnedTask(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	result := &TaskStatus{TaskID: task.ID, Status: task.Status, Error: task.Error}
	if task.Status == domain.Completed {
		result.Result = publicQuiz(task)
	}
	return result, nil
}

// publicQuiz 构造作答前的题目与配图视图，隐藏正确答案和讲解。
func publicQuiz(task *domain.Task) *PublicQuiz {
	questions := make([]PublicQuestion, 0, len(task.Quiz.Questions))
	for _, item := range task.Quiz.Questions {
		question := PublicQuestion{Question: item.Question}
		if task.Quiz.ImageKeys[item.ID] != "" {
			question.ImageURL = "/api/quiz-tasks/" + task.ID + "/images/" + item.ID
		}
		questions = append(questions, question)
	}
	return &PublicQuiz{
		QuizID: task.ID, Title: task.Quiz.Title, Summary: task.Quiz.Summary, Questions: questions,
		Sources: task.Quiz.Sources, WebNotices: task.Quiz.WebNotices,
		KnowledgeSource: task.Quiz.KnowledgeSource, ImageNotices: task.Quiz.ImageNotices,
	}
}

func (s *Service) Image(ctx context.Context, ownerID, taskID, questionID string) (io.ReadCloser, string, error) {
	task, err := s.repo.OwnedTask(ctx, ownerID, taskID)
	if err != nil {
		return nil, "", err
	}
	if task == nil || task.Status != domain.Completed || task.Quiz.ImageKeys[questionID] == "" {
		return nil, "", response.NewBizError(response.NotFound)
	}
	if s.storage == nil {
		return nil, "", response.NewBizError(response.Unavailable)
	}
	body, contentType, err := s.storage.OpenImage(ctx, task.Quiz.ImageKeys[questionID])
	if err != nil {
		return nil, "", response.NewBizErrorWithDetail(response.Unavailable, "配图暂时无法读取")
	}
	return body, contentType, nil
}

// Submit 根据已保存的测验判分，同一幂等键只发放一次经验值。
func (s *Service) Submit(ctx context.Context, ownerID, quizID, key string, answers []domain.Answer) (*ScoreResult, bool, error) {
	task, err := s.repo.OwnedTask(ctx, ownerID, quizID)
	if err != nil {
		return nil, false, err
	}
	if task == nil || task.Status != domain.Completed {
		return nil, false, response.NewBizError(response.NotFound)
	}
	score, err := grade(task.Quiz.Questions, answers)
	if err != nil {
		return nil, false, err
	}
	result, created, err := s.repo.SaveSubmission(ctx, domain.Submission{
		OwnerID: ownerID, QuizID: task.ID, IdempotencyKey: key,
		Score: score, ExperienceGained: 10 + 2*score.CorrectCount,
	})
	if err != nil {
		return nil, false, err
	}
	if !created && (result.QuizID != task.ID || !sameAnswers(result.Score.Results, score.Results)) {
		return nil, false, response.NewBizErrorWithDetail(response.Conflict, "Idempotency-Key 已用于其他作答")
	}
	body := scoreResult(result)
	return &body, created, nil
}

func sameAnswers(saved, current []domain.AnswerResult) bool {
	if len(saved) != len(current) {
		return false
	}
	for i, old := range saved {
		newAnswer := current[i]
		if old.QuestionID != newAnswer.QuestionID || len(old.SelectedOptionIDs) != len(newAnswer.SelectedOptionIDs) {
			return false
		}
		if (old.DurationMS == nil) != (newAnswer.DurationMS == nil) ||
			old.DurationMS != nil && *old.DurationMS != *newAnswer.DurationMS {
			return false
		}
		for _, option := range old.SelectedOptionIDs {
			if !slices.Contains(newAnswer.SelectedOptionIDs, option) {
				return false
			}
		}
	}
	return true
}

func (s *Service) Report(ctx context.Context, ownerID, id string) (*ReportStatus, error) {
	submission, err := s.ownedSubmission(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	return reportStatus(submission), nil
}

func (s *Service) SubmissionDetail(ctx context.Context, ownerID, id string) (*SubmissionDetail, error) {
	submission, err := s.ownedSubmission(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	task, err := s.repo.OwnedTask(ctx, ownerID, submission.QuizID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.Status != domain.Completed || task.Quiz == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	return &SubmissionDetail{
		Topic: task.Request.Topic, Quiz: publicQuiz(task), Report: reportStatus(submission),
		AverageDurationMS: averageDuration(submission.Score.Results),
	}, nil
}

func (s *Service) ownedSubmission(ctx context.Context, ownerID, id string) (*domain.Submission, error) {
	submission, err := s.repo.OwnedSubmission(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if submission == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	return submission, nil
}

func reportStatus(submission *domain.Submission) *ReportStatus {
	return &ReportStatus{
		ScoreResult: scoreResult(submission),
		Status:      submission.Status, Feedback: submission.Feedback, Error: submission.Error,
	}
}

func averageDuration(results []domain.AnswerResult) *int64 {
	var durations []int64
	for _, result := range results {
		if result.DurationMS != nil {
			durations = append(durations, *result.DurationMS)
		}
	}
	count := int64(len(durations))
	if count == 0 {
		return nil
	}
	// Divide before summing so a valid int64 duration cannot overflow.
	var average, remainder int64
	for _, duration := range durations {
		average += duration / count
		remainder += duration % count
	}
	average += (remainder + count/2) / count
	return &average
}

// History 在同一个只读快照中读取总数和当前页。
func (s *Service) History(ctx context.Context, ownerID string, page, pageSize int) (domain.HistoryPage, error) {
	if page < 1 || page > 1000000 || pageSize < 1 || pageSize > 50 {
		return domain.HistoryPage{}, invalid("page 必须介于 1 和 1000000 之间，pageSize 必须介于 1 和 50 之间")
	}
	var history domain.HistoryPage
	err := s.tx.WithinTx(ctx, port.ReadSnapshot, func(ctx context.Context) error {
		var err error
		history, err = s.repo.History(ctx, ownerID, page, pageSize)
		return err
	})
	if err != nil {
		return domain.HistoryPage{}, err
	}
	return history, nil
}

func scoreResult(submission *domain.Submission) ScoreResult {
	return ScoreResult{
		SubmissionID: submission.ID, QuizID: submission.QuizID, Score: submission.Score,
		ExperienceGained: submission.ExperienceGained, CreatedAt: submission.CreatedAt,
	}
}

// grade 校验每题只提交一份答案，多选题按选项集合判分。
func grade(questions []domain.GradedQuestion, answers []domain.Answer) (domain.Score, error) {
	score := domain.Score{
		QuestionCount: len(questions),
		Results:       make([]domain.AnswerResult, 0, len(questions)),
	}
	if len(answers) != len(questions) {
		return score, invalid("answers 必须包含每道题的一份答案")
	}
	byQuestion := make(map[string]domain.Answer, len(answers))
	for _, answer := range answers {
		if _, exists := byQuestion[answer.QuestionID]; exists {
			return score, invalid("题目不能重复提交")
		}
		if answer.DurationMS != nil && *answer.DurationMS < 0 {
			return score, invalid("durationMs 必须是非负整数")
		}
		byQuestion[answer.QuestionID] = answer
	}

	for _, question := range questions {
		answer := byQuestion[question.ID]
		selected := answer.SelectedOptionIDs
		if len(selected) == 0 || question.Type != "multiple" && len(selected) != 1 {
			return score, invalid(fmt.Sprintf("题目 %s 的选项数量无效", question.ID))
		}
		options := make(map[string]bool, len(question.Options))
		for _, option := range question.Options {
			options[option.ID] = true
		}
		for _, id := range selected {
			if !options[id] {
				return score, invalid(fmt.Sprintf("题目 %s 包含不存在或重复的选项", question.ID))
			}
			delete(options, id)
		}
		correct := len(selected) == len(question.CorrectOptionIDs)
		for _, id := range selected {
			correct = correct && slices.Contains(question.CorrectOptionIDs, id)
		}
		if correct {
			score.CorrectCount++
		}
		score.Results = append(score.Results, domain.AnswerResult{
			Answer:           answer,
			CorrectOptionIDs: question.CorrectOptionIDs, Correct: correct, Explanation: question.Explanation,
		})
	}
	return score, nil
}

func invalid(detail string) error {
	return response.NewBizErrorWithDetail(response.ParamsError, detail)
}

func validDifficulty(difficulty string) bool {
	return difficulty == "easy" || difficulty == "medium" || difficulty == "hard"
}
