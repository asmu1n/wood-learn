package workflow

import (
	"context"

	"wood-learn/backend/internal/module/quiz"
	"wood-learn/backend/internal/port"
)

type reference struct {
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
}

type webContext struct {
	references []reference
	sources    []quiz.Source
	notices    []quiz.Notice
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
