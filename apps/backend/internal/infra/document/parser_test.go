package document

import "testing"

func TestParserRejectsLegacyPDFJob(t *testing.T) {
	text, err := (Parser{}).Text(t.Context(), "pdf", []byte("%PDF-1.4\n"))
	if err == nil || text != "" {
		t.Fatalf("legacy PDF job returned text %q, err = %v", text, err)
	}
}
