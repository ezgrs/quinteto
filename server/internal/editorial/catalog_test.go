package editorial

import (
	"testing"

	"ezgrs/quinteto/server/internal/gameplay"
)

func TestMaskExample(t *testing.T) {
	cases := []struct {
		name, explanation, answer, want string
	}{
		{"punctuation and case", "«ÚMIDO», disse ela.", "úmido", "«___», disse ela."},
		{"combining accent", "O chão estava u\u0301mido.", "úmido", "O chão estava ___."},
		{"whole word", "A garoa passou e vieram garoas.", "garoa", "A ___ passou e vieram garoas."},
		{"missing answer", "As garoas passaram.", "garoa", ""},
		{"repeated answer", "A garoa de ontem era uma garoa leve.", "garoa", ""},
		{"already blanked", "A garoa caiu sobre ___.", "garoa", ""},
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
			{ID: "chuva", Relation: gameplay.Synonym, Term: "chuvisco", Context: "Houve um chuvisco.", Answer: "garoa", Explanation: "Houve uma garoa."},
			{ID: "seco", Relation: gameplay.Antonym, Term: "seco", Context: "O piso estava seco.", Answer: "úmido", Explanation: "O piso estava úmido pela garoa."},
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
