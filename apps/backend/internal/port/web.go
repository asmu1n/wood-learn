package port

import "context"

type WebArticle struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

type WebLookup interface {
	Search(context.Context, string) ([]WebArticle, error)
	Extract(context.Context, []string) ([]WebArticle, error)
}
