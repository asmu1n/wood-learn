package quiz

import (
	"context"
	"time"
)

type Repository interface {
	CreateTask(context.Context, Request) (string, error)
	Task(context.Context, string) (*Task, error)
	ClaimTask(context.Context, time.Duration) (*Task, error)
	FinishTask(context.Context, Task) error

	CreateSubmission(context.Context, string, Score) (string, error)
	Submission(context.Context, string) (*Submission, error)
	ClaimSubmission(context.Context, time.Duration) (*Submission, error)
	FinishSubmission(context.Context, Submission) error
}
