package quiz

import "time"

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
