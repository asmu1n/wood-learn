package knowledge

import "errors"

var (
	ErrDocumentLimit    = errors.New("document limit reached")
	ErrDocumentMissing  = errors.New("document not found")
	ErrDocumentNotReady = errors.New("document is not ready")
	ErrDocumentInUse    = errors.New("document has an active quiz task")
)
