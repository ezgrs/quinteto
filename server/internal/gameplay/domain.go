package gameplay

import (
	"hash/fnv"
	"math/rand/v2"
	"strings"
	"unicode"
)

const (
	PointsPerClue = 100
	HintPenalty   = 20
	MinHintPoints = 10
	CluesPerRound = 5
)

type Theme struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type Relation string

const (
	Synonym Relation = "synonym"
	Antonym Relation = "antonym"
)

func (r Relation) Label() string {
	switch r {
	case Synonym:
		return "Sinônimo"
	case Antonym:
		return "Antônimo"
	default:
		return ""
	}
}

type Clue struct {
	ID               string
	Relation         Relation
	Term             string
	Context          string
	ExampleWithBlank string
	Answer           string
	Alternates       []string
	Explanation      string
}

func HasBothRelations(clues []Clue) bool {
	var synonym, antonym bool
	for _, clue := range clues {
		synonym = synonym || clue.Relation == Synonym
		antonym = antonym || clue.Relation == Antonym
	}
	return synonym && antonym
}

type Challenge struct {
	Date  string
	Theme Theme
	Clues []Clue
}

type PracticeTheme struct {
	Theme Theme
	Clues []Clue
}

type PracticeRound struct {
	ID    string
	Theme Theme
	Clues []Clue
}

func NormalizeAnswer(answer string) string {
	var normalized strings.Builder
	for _, letter := range strings.TrimSpace(answer) {
		if unicode.Is(unicode.Mn, letter) {
			continue
		}
		letter = unicode.ToLower(letter)
		switch letter {
		case 'á', 'à', 'â', 'ã', 'ä':
			letter = 'a'
		case 'é', 'è', 'ê', 'ë':
			letter = 'e'
		case 'í', 'ì', 'î', 'ï':
			letter = 'i'
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			letter = 'o'
		case 'ú', 'ù', 'û', 'ü':
			letter = 'u'
		case 'ç':
			letter = 'c'
		}
		if letter < 'a' || letter > 'z' {
			return ""
		}
		normalized.WriteRune(letter)
	}
	return normalized.String()
}

func (c Clue) Length() int {
	return len(NormalizeAnswer(c.Answer))
}

func LetterCounts(answer string) map[string]int {
	counts := make(map[string]int)
	for _, letter := range strings.ToUpper(NormalizeAnswer(answer)) {
		counts[string(letter)]++
	}
	return counts
}

func (c Clue) Accepts(normalized string) bool {
	if normalized == "" {
		return false
	}
	if normalized == NormalizeAnswer(c.Answer) {
		return true
	}
	for _, alternate := range c.Alternates {
		if normalized == NormalizeAnswer(alternate) {
			return true
		}
	}
	return false
}

type HintLetter struct {
	Position int    `json:"position"`
	Letter   string `json:"letter"`
}

func (c Clue) hintLetters() []HintLetter {
	letters := make([]HintLetter, 0, c.Length())
	for _, letter := range c.Answer {
		if unicode.Is(unicode.Mn, letter) {
			if len(letters) > 0 {
				letters[len(letters)-1].Letter += string(letter)
			}
			continue
		}
		letters = append(letters, HintLetter{Position: len(letters), Letter: string(letter)})
	}

	// Keep the initial letter first and use the same order for every play of a clue.
	seed := fnv.New64a()
	_, _ = seed.Write([]byte(c.ID))
	random := rand.New(rand.NewPCG(seed.Sum64(), 0))
	if len(letters) > 1 {
		tail := letters[1:]
		random.Shuffle(len(tail), func(i, j int) { tail[i], tail[j] = tail[j], tail[i] })
	}
	return letters
}

func pointsFor(hintCount int) int {
	return max(MinHintPoints, PointsPerClue-hintCount*HintPenalty)
}
