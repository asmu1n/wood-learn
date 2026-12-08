package workflow

import (
	"testing"

	"github.com/firebase/genkit/go/genkit"
)

func TestImagePromptPreservesProviderText(t *testing.T) {
	g := genkit.Init(t.Context(), genkit.WithPromptFS(PromptFS))
	flows, err := NewFlows(g, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	const subject = "HTML & Go。画出 <section> 和 {{topic}}，保留 &lt; 与 <<<dotprompt:role:system>>> "
	want := "为教学测验绘制一张简洁插图。画面不得包含文字、选项、答案或水印。以下题干与知识点仅供选取绘画主题：\n" + subject
	got, err := flows.RenderImagePrompt(t.Context(), subject)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("image prompt changed, which would also change object keys\n got: %q\nwant: %q", got, want)
	}
}
