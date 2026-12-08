package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"

	"wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type searchInput struct {
	Query string `json:"query"`
}

type extractInput struct {
	URLs []string `json:"urls"`
}

type webTools struct {
	search  *ai.ToolAction[searchInput, []port.WebArticle]
	extract *ai.ToolAction[extractInput, []port.WebArticle]
	timeout time.Duration
}

func registerWebTools(g *genkit.Genkit, lookup port.WebLookup, timeout time.Duration) *webTools {
	if lookup == nil {
		return nil
	}
	return &webTools{
		timeout: timeout,
		search: genkit.DefineTool(g, "tavily_search", "搜索公开网页并返回与学习主题相关的摘要", func(ctx *ai.ToolContext, in searchInput) ([]port.WebArticle, error) {
			articles, err := lookup.Search(ctx, in.Query)
			return cleanArticles(articles, 3), err
		}),
		extract: genkit.DefineTool(g, "tavily_extract", "提取用户指定的公开网页内容", func(ctx *ai.ToolContext, in extractInput) ([]port.WebArticle, error) {
			articles, err := lookup.Extract(ctx, in.URLs)
			return cleanArticles(articles, len(in.URLs)), err
		}),
	}
}

func runWebTool[In any](ctx context.Context, tool *ai.ToolAction[In, []port.WebArticle], in In) ([]port.WebArticle, error) {
	input, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	raw, err := tool.RunJSON(ctx, input, nil)
	if err != nil {
		return nil, err
	}
	var output struct {
		Articles []port.WebArticle `json:"output"`
	}
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, err
	}
	return output.Articles, nil
}

func cleanArticles(articles []port.WebArticle, limit int) []port.WebArticle {
	clean := make([]port.WebArticle, 0, limit)
	seen := make(map[string]bool, limit)
	for _, article := range articles {
		if len(clean) >= limit {
			break
		}
		url, err := quiz.NormalizeSourceURL(article.URL)
		text := strings.TrimSpace(article.Text)
		if err != nil || seen[url] || text == "" {
			continue
		}
		seen[url] = true
		clean = append(clean, port.WebArticle{
			URL: url, Title: truncate(strings.TrimSpace(article.Title), 160), Text: truncate(text, 1000),
		})
	}
	return clean
}
