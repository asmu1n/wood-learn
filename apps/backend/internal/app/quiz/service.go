package quiz

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	domain "wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/pkg/response"
)

type Service struct {
	repo domain.Repository
}

func NewService(repo domain.Repository) *Service {
	return &Service{repo: repo}
}

type PublicQuiz struct {
	QuizID    string            `json:"quizId"`
	Title     string            `json:"title"`
	Summary   string            `json:"summary"`
	Questions []domain.Question `json:"questions"`
}

type TaskStatus struct {
	TaskID string        `json:"taskId"`
	Status domain.Status `json:"status"`
	Result *PublicQuiz   `json:"result,omitempty"`
	Error  string        `json:"error,omitempty"`
}

type ScoreResult struct {
	SubmissionID string `json:"submissionId"`
	domain.Score
}

type ReportStatus struct {
	ScoreResult
	Status   domain.Status    `json:"status"`
	Feedback *domain.Feedback `json:"feedback,omitempty"`
	Error    string           `json:"error,omitempty"`
}

func (s *Service) CreateTask(ctx context.Context, req domain.Request) (string, error) {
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
	return s.repo.CreateTask(ctx, req)
}

func (s *Service) Task(ctx context.Context, id string) (*TaskStatus, error) {
	task, err := s.repo.Task(ctx, id)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	result := &TaskStatus{TaskID: task.ID, Status: task.Status, Error: task.Error}
	if task.Status == domain.Completed {
		questions := make([]domain.Question, 0, len(task.Quiz.Questions))
		for _, item := range task.Quiz.Questions {
			questions = append(questions, item.Question)
		}
		result.Result = &PublicQuiz{
			QuizID: task.ID, Title: task.Quiz.Title, Summary: task.Quiz.Summary, Questions: questions,
		}
	}
	return result, nil
}

func (s *Service) Submit(ctx context.Context, quizID string, answers []domain.Answer) (*ScoreResult, error) {
	task, err := s.repo.Task(ctx, quizID)
	if err != nil {
		return nil, err
	}
	if task == nil || task.Status != domain.Completed {
		return nil, response.NewBizError(response.NotFound)
	}
	score, err := grade(task.Quiz.Questions, answers)
	if err != nil {
		return nil, err
	}
	id, err := s.repo.CreateSubmission(ctx, task.ID, score)
	if err != nil {
		return nil, err
	}
	return &ScoreResult{SubmissionID: id, Score: score}, nil
}

func (s *Service) Report(ctx context.Context, id string) (*ReportStatus, error) {
	submission, err := s.repo.Submission(ctx, id)
	if err != nil {
		return nil, err
	}
	if submission == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	return &ReportStatus{
		ScoreResult: ScoreResult{SubmissionID: submission.ID, Score: submission.Score},
		Status:      submission.Status, Feedback: submission.Feedback, Error: submission.Error,
	}, nil
}

func grade(questions []domain.GradedQuestion, answers []domain.Answer) (domain.Score, error) {
	score := domain.Score{
		QuestionCount: len(questions),
		Results:       make([]domain.AnswerResult, 0, len(questions)),
	}
	if len(answers) != len(questions) {
		return score, invalid("answers 必须包含每道题的一份答案")
	}
	byQuestion := make(map[string][]string, len(answers))
	for _, answer := range answers {
		if _, exists := byQuestion[answer.QuestionID]; exists {
			return score, invalid("题目不能重复提交")
		}
		byQuestion[answer.QuestionID] = answer.SelectedOptionIDs
	}

	for _, question := range questions {
		selected := byQuestion[question.ID]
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
			Answer:           domain.Answer{QuestionID: question.ID, SelectedOptionIDs: selected},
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
