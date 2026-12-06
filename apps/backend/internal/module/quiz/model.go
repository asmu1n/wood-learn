package quiz

import (
	"time"

	"wood-learn/backend/internal/module/knowledge"
)

type Status string

const (
	Pending   Status = "pending"
	Running   Status = "running"
	Completed Status = "completed"
	Failed    Status = "failed"
)

type Request struct {
	Topic          string   `json:"topic"`
	QuestionCount  int      `json:"questionCount"`
	Difficulty     string   `json:"difficulty"`
	WebSearch      bool     `json:"webSearch,omitempty"`
	SourceURLs     []string `json:"sourceUrls,omitempty"`
	DocumentID     string   `json:"documentId,omitempty"`
	GenerateImages bool     `json:"generateImages,omitempty"`
}

type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Question struct {
	ID             string   `json:"id"`
	Type           string   `json:"type"`
	Stem           string   `json:"stem"`
	Options        []Option `json:"options"`
	Difficulty     string   `json:"difficulty"`
	KnowledgePoint string   `json:"knowledgePoint"`
}

type GradedQuestion struct {
	Question
	CorrectOptionIDs []string `json:"correctOptionIds"`
	Explanation      string   `json:"explanation"`
}

type QuizContent struct {
	Title     string           `json:"title"`
	Summary   string           `json:"summary"`
	Questions []GradedQuestion `json:"questions"`
}

type Quiz struct {
	QuizContent
	Sources         []Source          `json:"sources,omitempty"`
	WebNotices      []Notice          `json:"webNotices,omitempty"`
	KnowledgeSource *knowledge.Source `json:"knowledgeSource,omitempty"`
	ImageKeys       map[string]string `json:"imageKeys,omitempty"`
	ImageNotices    []Notice          `json:"imageNotices,omitempty"`
}

type Task struct {
	OwnerID string
	ID      string
	Request Request
	Status  Status
	Lease   int64
	Quiz    *Quiz
	Error   string
}

type Answer struct {
	QuestionID        string   `json:"questionId"`
	SelectedOptionIDs []string `json:"selectedOptionIds"`
	DurationMS        *int64   `json:"durationMs,omitempty"`
}

type AnswerResult struct {
	Answer
	CorrectOptionIDs []string `json:"correctOptionIds"`
	Correct          bool     `json:"correct"`
	Explanation      string   `json:"explanation"`
}

type Score struct {
	CorrectCount  int            `json:"correctCount"`
	QuestionCount int            `json:"questionCount"`
	Results       []AnswerResult `json:"results"`
}

type Feedback struct {
	Summary         string   `json:"summary"`
	Recommendations []string `json:"recommendations"`
}

type Submission struct {
	ID               string
	OwnerID          string
	QuizID           string
	IdempotencyKey   string
	ExperienceGained int
	CreatedAt        time.Time
	Status           Status
	Lease            int64
	Score            Score
	Feedback         *Feedback
	Error            string
}

type HistoryItem struct {
	SubmissionID     string    `json:"submissionId"`
	QuizID           string    `json:"quizId"`
	Title            string    `json:"title"`
	CorrectCount     int       `json:"correctCount"`
	QuestionCount    int       `json:"questionCount"`
	ExperienceGained int       `json:"experienceGained"`
	ReportStatus     Status    `json:"reportStatus"`
	CreatedAt        time.Time `json:"createdAt"`
}

type HistoryPage struct {
	Items    []HistoryItem `json:"items"`
	Page     int           `json:"page"`
	PageSize int           `json:"pageSize"`
	Total    int           `json:"total"`
}
