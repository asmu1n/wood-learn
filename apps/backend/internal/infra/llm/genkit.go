package llm

import (
	"context"
	"io/fs"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/compat_oai"

	"wood-learn/backend/internal/config"
)

func NewGenkit(ctx context.Context, cfg config.LLM, prompts fs.FS) *genkit.Genkit {
	return genkit.Init(ctx,
		genkit.WithPlugins(&compat_oai.OpenAICompatible{
			Provider: cfg.Provider,
			BaseURL:  cfg.BaseURL,
			APIKey:   cfg.APIKey,
		}),
		genkit.WithDefaultModel(compat_oai.ActionName(cfg.Provider, cfg.Model)),
		genkit.WithPromptFS(prompts),
	)
}

func JSONObjectMode() ai.PromptExecuteOption {
	return ai.WithUse(ai.MiddlewareFunc(jsonObjectMode))
}

// jsonObjectMode keeps Genkit's schema instructions and local validation while
// sending the provider's documented json_object format.
func jsonObjectMode(context.Context) (*ai.Hooks, error) {
	return &ai.Hooks{WrapModel: func(ctx context.Context, params *ai.ModelParams, next ai.ModelNext) (*ai.ModelResponse, error) {
		request := *params.Request
		if request.Output != nil && request.Output.Format == ai.OutputFormatJSON {
			output := *request.Output
			output.Schema = nil
			request.Output = &output
		}
		return next(ctx, &ai.ModelParams{Request: &request, Callback: params.Callback})
	}}, nil
}
