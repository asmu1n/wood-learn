package quiz

import "wood-learn/backend/internal/module/knowledge"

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

type Source struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Kind  string `json:"kind"`
}

type Notice struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ImageGrant struct {
	TaskID  string
	OwnerID string
	Day     string
	Granted int
}
