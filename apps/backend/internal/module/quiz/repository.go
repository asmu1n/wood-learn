package quiz

import (
	"context"
	"time"
)

type Repository interface {
	HasActiveDocumentTask(ctx context.Context, ownerID, documentID string) (bool, error)
	CreateTask(ctx context.Context, ownerID string, request Request) (string, error)
	Task(context.Context, string) (*Task, error)
	OwnedTask(ctx context.Context, ownerID, id string) (*Task, error)
	ClaimTask(context.Context, time.Duration) (*Task, error)
	FinishTask(context.Context, Task) error

	SaveSubmission(ctx context.Context, submission Submission) (saved *Submission, created bool, err error)
	OwnedSubmission(ctx context.Context, ownerID, id string) (*Submission, error)
	History(ctx context.Context, ownerID string, page, pageSize int) (HistoryPage, error)
	ClaimSubmission(context.Context, time.Duration) (*Submission, error)
	FinishSubmission(context.Context, Submission) error
}

type ImageGrants interface {
	FindImageGrant(ctx context.Context, taskID string) (*ImageGrant, error)
	UsedImageGrants(ctx context.Context, ownerID, day string) (int, error)
	CreateImageGrant(ctx context.Context, grant ImageGrant) error
}
