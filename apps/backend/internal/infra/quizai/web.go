package quizai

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

type reference struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

type webContext struct {
	references []reference
	sources    []quiz.Source
	notices    []quiz.Notice
}

func newWebTools(g *genkit.Genkit, lookup port.WebLookup, timeout time.Duration) *webTools {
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

// collect calls at most one search and one extract tool with request-owned
// inputs. The model receives bounded reference data after retrieval.
func (w *webTools) collect(ctx context.Context, req quiz.Request) webContext {
	var result webContext
	if !req.WebSearch && len(req.SourceURLs) == 0 {
		return result
	}
	if w == nil {
		result.note("web_unavailable", "联网服务未启用或未配置，本次根据主题出题")
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, w.timeout)
	defer cancel()

	if len(req.SourceURLs) > 0 {
		articles, err := runWebTool(ctx, w.extract, extractInput{URLs: req.SourceURLs})
		switch {
		case err != nil:
			result.note("extract_unavailable", "暂时无法提取指定网页")
		case len(articles) == 0:
			result.note("extract_empty", "指定网页没有可用内容")
		case len(articles) < len(req.SourceURLs):
			result.note("extract_partial", "部分指定网页没有可用内容")
		}
		result.add(articles, "extract")
	}
	if req.WebSearch {
		articles, err := runWebTool(ctx, w.search, searchInput{Query: truncate(req.Topic, 400)})
		switch {
		case err != nil:
			result.note("search_unavailable", "联网搜索暂不可用")
		case len(articles) == 0:
			result.note("search_empty", "联网搜索没有返回可用内容")
		}
		result.add(articles, "search")
	}

	if len(result.references) > 0 {
		limit := min(1000, 3000/len(result.references))
		for i := range result.references {
			result.references[i].Text = truncate(result.references[i].Text, limit)
		}
	}
	return result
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

func (w *webContext) note(code, message string) {
	w.notices = append(w.notices, quiz.Notice{Code: code, Message: message})
}

func (w *webContext) add(articles []port.WebArticle, kind string) {
	seen := make(map[string]bool, len(w.sources))
	for _, source := range w.sources {
		seen[source.URL] = true
	}
	for _, article := range articles {
		if seen[article.URL] {
			continue
		}
		w.sources = append(w.sources, quiz.Source{URL: article.URL, Title: article.Title, Kind: kind})
		w.references = append(w.references, reference{Title: article.Title, Text: article.Text})
	}
}

func truncate(text string, limit int) string {
	for index := range text {
		if limit == 0 {
			return text[:index]
		}
		limit--
	}
	return text
}
