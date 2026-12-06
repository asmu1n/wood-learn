package quiz

type Status string

const (
	Pending   Status = "pending"
	Running   Status = "running"
	Completed Status = "completed"
	Failed    Status = "failed"
)

type Request struct {
	Topic         string `json:"topic"`
	QuestionCount int    `json:"questionCount"`
	Difficulty    string `json:"difficulty"`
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

type Quiz struct {
	Title     string           `json:"title"`
	Summary   string           `json:"summary"`
	Questions []GradedQuestion `json:"questions"`
}

type Task struct {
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
	ID       string
	QuizID   string
	Status   Status
	Lease    int64
	Score    Score
	Feedback *Feedback
	Error    string
}
