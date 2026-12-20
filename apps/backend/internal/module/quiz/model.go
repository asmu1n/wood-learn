package quiz

import "wood-learn/backend/internal/module/knowledge"

type Status string

const (
	Pending   Status = "pending"
	Running   Status = "running"
	Completed Status = "completed"
	Failed    Status = "failed"
)

type Level string

const (
	EASY   Level = "easy"
	MEDIUM Level = "medium"
	HARD   Level = "hard"
	MIXED  Level = "mixed"
)

type Request struct {
	Topic          string   `json:"topic"`
	QuestionCount  int      `json:"questionCount"`
	Difficulty     Level    `json:"difficulty"`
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
	Difficulty     Level    `json:"difficulty"`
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
	Sources         []Source          `json:"sources,omitempty"`         // 生成的题目引用的来源
	WebNotices      []Notice          `json:"webNotices,omitempty"`      // 网页检索相关通知
	KnowledgeSource *knowledge.Source `json:"knowledgeSource,omitempty"` // 知识来源文档
	ImageKeys       map[string]string `json:"imageKeys,omitempty"`       // 配图键值对
	ImageNotices    []Notice          `json:"imageNotices,omitempty"`    // 配图相关通知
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
	Code    string `json:"code"`    // 信息代码
	Message string `json:"message"` // 具体信息
}

type ImageGrant struct {
	TaskID  string // 任务ID
	OwnerID string // 拥有者ID
	Day     string // 日期
	Granted int    // 配图数量
}
