package editorial

import (
	"testing"

	"ezgrs/quinteto/server/internal/gameplay"
)

func TestMaskExample(t *testing.T) {
	cases := []struct {
		name, explanation, answer, want string
	}{
		{"punctuation and case", "«ÚMIZA», disse ela.", "úmiza", "«___», disse ela."},
		{"combining accent", "A palavra era u\u0301miza.", "úmiza", "A palavra era ___."},
		{"whole word", "A gatra apareceu entre as gatras.", "gatra", "A ___ apareceu entre as gatras."},
		{"missing answer", "As gatras apareceram.", "gatra", ""},
		{"repeated answer", "Uma gatra apareceu ao lado de outra gatra.", "gatra", ""},
		{"already blanked", "A gatra apareceu sobre ___.", "gatra", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := maskExample(tc.explanation, gameplay.NormalizeAnswer(tc.answer))
			if tc.want == "" {
				if err == nil {
					t.Fatalf("unexpected example: %q", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("maskExample: got %q (%v), want %q", got, err, tc.want)
			}
		})
	}
}

func TestCompileThemeRejectsAnAnswerInAnotherExample(t *testing.T) {
	group := themedEntries{
		Theme: gameplay.Theme{ID: "tempo", Title: "Tempo"},
		Clues: []entry{
			{ID: "chuva", Relation: gameplay.Synonym, Term: "chuvisco", Context: "Houve um chuvisco.", Answer: "gatra", Explanation: "Houve uma gatra."},
			{ID: "seco", Relation: gameplay.Antonym, Term: "seco", Context: "O piso estava seco.", Answer: "úmiza", Explanation: "O piso estava úmiza pela gatra."},
		},
	}
	if _, err := compileTheme(group, map[string]bool{}, map[string]string{}, map[string]string{}); err == nil {
		t.Fatal("accepted an example containing another clue's answer")
	}
}

func TestAlternateAnswerUsesSameLetterCounts(t *testing.T) {
	clue := entry{
		ID: "variante", Relation: gameplay.Synonym, Term: "expressão",
		Context: "A expressão era breve.", Answer: "termo", Explanation: "O termo era breve.",
		Alternates: []string{"temor"},
	}
	if err := validateEntry(clue, map[string]string{}); err != nil {
		t.Fatalf("same letter counts should be allowed: %v", err)
	}
	clue.Alternates = []string{"tenso"}
	if err := validateEntry(clue, map[string]string{}); err == nil {
		t.Fatal("accepted an alternate needing different letters")
	}
}
