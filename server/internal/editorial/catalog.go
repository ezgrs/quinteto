package editorial

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"ezgrs/quinteto/server/internal/gameplay"
)

type source struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	License string `json:"license"`
	Version string `json:"version"`
}

type entry struct {
	ID          string            `json:"id"`
	Relation    gameplay.Relation `json:"relation"`
	Term        string            `json:"term"`
	Context     string            `json:"context"`
	Answer      string            `json:"answer"`
	Alternates  []string          `json:"alternates,omitempty"`
	Explanation string            `json:"explanation"`
	Sources     []source          `json:"sources,omitempty"`
}

type themedEntries struct {
	Theme gameplay.Theme `json:"theme"`
	Clues []entry        `json:"clues"`
}

type scheduledEntries struct {
	Date string `json:"date"`
	themedEntries
}

type catalogFile struct {
	Version  int                `json:"version"`
	Daily    []scheduledEntries `json:"daily"`
	Practice []themedEntries    `json:"practice"`
}

type Catalog struct {
	challenges    map[string]gameplay.Challenge
	practice      []gameplay.PracticeTheme
	practiceClues map[string]gameplay.Clue
	dates         []string
}

func Load(reader io.Reader) (*Catalog, error) {
	file, err := decode(reader)
	if err != nil {
		return nil, err
	}
	return compile(file)
}

// Normalize validates an editorial document and returns a stable copy for import.
func Normalize(reader io.Reader) ([]byte, error) {
	file, err := decode(reader)
	if err != nil {
		return nil, err
	}
	if _, err := compile(file); err != nil {
		return nil, err
	}
	slices.SortFunc(file.Daily, func(a, b scheduledEntries) int {
		return strings.Compare(a.Date, b.Date)
	})
	return json.Marshal(file)
}

func decode(reader io.Reader) (catalogFile, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var file catalogFile
	if err := decoder.Decode(&file); err != nil {
		return catalogFile{}, fmt.Errorf("ler catálogo: %w", err)
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return catalogFile{}, errors.New("catálogo deve conter um único documento JSON")
	}
	if file.Version != 2 {
		return catalogFile{}, fmt.Errorf("versão de catálogo não reconhecida: %d", file.Version)
	}
	return file, nil
}

var validID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var wordPattern = regexp.MustCompile(`[\p{L}\p{M}]+`)

const exampleBlank = "___"

func compile(file catalogFile) (*Catalog, error) {
	catalog := &Catalog{
		challenges:    make(map[string]gameplay.Challenge, len(file.Daily)),
		practiceClues: make(map[string]gameplay.Clue),
	}
	entryIDs := map[string]bool{}
	dailyAnswers := map[string]string{}
	practiceAnswers := map[string]string{}
	themeTitles := map[string]string{}

	for _, daily := range file.Daily {
		if _, err := time.Parse(time.DateOnly, daily.Date); err != nil {
			return nil, fmt.Errorf("data inválida: %q", daily.Date)
		}
		if _, exists := catalog.challenges[daily.Date]; exists {
			return nil, fmt.Errorf("dois desafios para %s", daily.Date)
		}
		if len(daily.Clues) != gameplay.CluesPerRound {
			return nil, fmt.Errorf("%s precisa de %d pistas", daily.Date, gameplay.CluesPerRound)
		}
		clues, err := compileTheme(daily.themedEntries, entryIDs, dailyAnswers, themeTitles)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", daily.Date, err)
		}
		catalog.challenges[daily.Date] = gameplay.Challenge{Date: daily.Date, Theme: daily.Theme, Clues: clues}
		catalog.dates = append(catalog.dates, daily.Date)
	}

	practiceThemes := map[string]bool{}
	for _, practice := range file.Practice {
		if practiceThemes[practice.Theme.ID] {
			return nil, fmt.Errorf("tema de treino duplicado: %s", practice.Theme.ID)
		}
		practiceThemes[practice.Theme.ID] = true
		if len(practice.Clues) < gameplay.CluesPerRound {
			return nil, fmt.Errorf("tema de treino %s precisa de ao menos %d pistas", practice.Theme.ID, gameplay.CluesPerRound)
		}
		clues, err := compileTheme(practice, entryIDs, practiceAnswers, themeTitles)
		if err != nil {
			return nil, fmt.Errorf("treino %s: %w", practice.Theme.ID, err)
		}
		for _, clue := range clues {
			catalog.practiceClues[clue.ID] = clue
		}
		catalog.practice = append(catalog.practice, gameplay.PracticeTheme{Theme: practice.Theme, Clues: clues})
	}
	if len(catalog.dates) == 0 || len(catalog.practice) < 3 {
		return nil, errors.New("catálogo exige ao menos um desafio diário e três temas de treino")
	}
	for answer, clueID := range practiceAnswers {
		if dailyID, ok := dailyAnswers[answer]; ok {
			return nil, fmt.Errorf("resposta reutilizada entre diário e treino: %s e %s", dailyID, clueID)
		}
	}
	slices.Sort(catalog.dates)
	return catalog, nil
}

func compileTheme(group themedEntries, ids map[string]bool, answers, themeTitles map[string]string) ([]gameplay.Clue, error) {
	if !validID.MatchString(group.Theme.ID) || strings.TrimSpace(group.Theme.Title) == "" {
		return nil, fmt.Errorf("tema inválido: %q", group.Theme.ID)
	}
	if previous, ok := themeTitles[group.Theme.ID]; ok && previous != group.Theme.Title {
		return nil, fmt.Errorf("títulos diferentes para o tema %s", group.Theme.ID)
	}
	themeTitles[group.Theme.ID] = group.Theme.Title
	clues := make([]gameplay.Clue, 0, len(group.Clues))
	for _, candidate := range group.Clues {
		if !validID.MatchString(candidate.ID) || ids[candidate.ID] {
			return nil, fmt.Errorf("ID de pista inválido ou duplicado: %q", candidate.ID)
		}
		ids[candidate.ID] = true
		if err := validateEntry(candidate, answers); err != nil {
			return nil, fmt.Errorf("pista %s: %w", candidate.ID, err)
		}
		explanation := strings.TrimSpace(candidate.Explanation)
		example, err := maskExample(explanation, gameplay.NormalizeAnswer(candidate.Answer))
		if err != nil {
			return nil, fmt.Errorf("pista %s: %w", candidate.ID, err)
		}
		clues = append(clues, gameplay.Clue{
			ID: candidate.ID, Relation: candidate.Relation, Term: strings.TrimSpace(candidate.Term),
			Context: strings.TrimSpace(candidate.Context), ExampleWithBlank: example,
			Answer: candidate.Answer, Alternates: candidate.Alternates, Explanation: explanation,
		})
	}
	if !gameplay.HasBothRelations(clues) {
		return nil, errors.New("cada grupo precisa de pistas de sinônimo e antônimo")
	}
	groupAnswers := make(map[string]string, len(clues))
	for _, clue := range clues {
		for _, spelling := range append([]string{clue.Answer}, clue.Alternates...) {
			groupAnswers[gameplay.NormalizeAnswer(spelling)] = clue.ID
		}
	}
	for _, clue := range clues {
		for _, word := range wordPattern.FindAllString(clue.Context+" "+clue.ExampleWithBlank, -1) {
			if id, found := groupAnswers[gameplay.NormalizeAnswer(word)]; found {
				return nil, fmt.Errorf("a pista pública %s contém uma resposta da pista %s", clue.ID, id)
			}
		}
	}
	return clues, nil
}

func validateEntry(candidate entry, answers map[string]string) error {
	base := gameplay.NormalizeAnswer(candidate.Answer)
	if len(base) < 3 || len(base) > 10 || candidate.Answer != strings.TrimSpace(candidate.Answer) {
		return errors.New("resposta deve ser uma palavra de 3 a 10 letras")
	}
	if candidate.Relation.Label() == "" {
		return errors.New("relação deve ser synonym ou antonym")
	}
	term := gameplay.NormalizeAnswer(candidate.Term)
	if term == "" || strings.TrimSpace(candidate.Explanation) == "" {
		return errors.New("palavra de referência e frase de uso são obrigatórias")
	}
	contextContainsTerm := slices.ContainsFunc(wordPattern.FindAllString(candidate.Context, -1), func(word string) bool {
		return gameplay.NormalizeAnswer(word) == term
	})
	if !contextContainsTerm {
		return errors.New("a frase de contexto precisa conter a palavra de referência")
	}
	for _, spelling := range append([]string{candidate.Answer}, candidate.Alternates...) {
		normalized := gameplay.NormalizeAnswer(spelling)
		if len(normalized) != len(base) || normalized[0] != base[0] {
			return fmt.Errorf("alternativa %q precisa ter o mesmo tamanho e a mesma inicial", spelling)
		}
		if spelling != candidate.Answer && !maps.Equal(gameplay.LetterCounts(spelling), gameplay.LetterCounts(candidate.Answer)) {
			return fmt.Errorf("alternativa %q precisa usar as mesmas letras nas mesmas quantidades", spelling)
		}
		if previous, found := answers[normalized]; found {
			return fmt.Errorf("resposta normalizada duplicada: %s e %s", previous, candidate.ID)
		}
		answers[normalized] = candidate.ID
	}
	for _, source := range candidate.Sources {
		if strings.TrimSpace(source.Name) == "" || !strings.HasPrefix(source.URL, "https://") ||
			strings.TrimSpace(source.License) == "" || strings.TrimSpace(source.Version) == "" {
			return errors.New("fonte precisa de nome, URL HTTPS, licença e versão")
		}
	}
	return nil
}

func maskExample(explanation, normalizedAnswer string) (string, error) {
	if strings.Contains(explanation, exampleBlank) {
		return "", errors.New("a frase de uso precisa estar completa")
	}
	var match []int
	for _, word := range wordPattern.FindAllStringIndex(explanation, -1) {
		if gameplay.NormalizeAnswer(explanation[word[0]:word[1]]) != normalizedAnswer {
			continue
		}
		if match != nil {
			return "", errors.New("a frase de uso deve conter a resposta uma única vez")
		}
		match = word
	}
	if match == nil {
		return "", errors.New("a frase de uso deve conter a resposta uma única vez")
	}
	return explanation[:match[0]] + exampleBlank + explanation[match[1]:], nil
}

func (c *Catalog) Challenge(date string) (gameplay.Challenge, bool) {
	challenge, ok := c.challenges[date]
	return challenge, ok
}

func (c *Catalog) PracticeThemes() []gameplay.PracticeTheme {
	return c.practice
}

func (c *Catalog) PracticeClue(id string) (gameplay.Clue, bool) {
	clue, ok := c.practiceClues[id]
	return clue, ok
}

func (c *Catalog) Summary() (first, last string, daily, themes, clues int) {
	return c.dates[0], c.dates[len(c.dates)-1], len(c.dates), len(c.practice), len(c.practiceClues)
}

func (c *Catalog) ValidateRelease() error {
	if len(c.dates) < 30 || len(c.practice) < 12 {
		return errors.New("lançamento exige 30 dias e 12 temas de treino")
	}
	date, _ := time.Parse(time.DateOnly, c.dates[0])
	for _, scheduled := range c.dates {
		if expected := date.Format(time.DateOnly); scheduled != expected {
			return fmt.Errorf("dia sem publicação: %s", expected)
		}
		date = date.AddDate(0, 0, 1)
	}
	for _, theme := range c.practice {
		if len(theme.Clues) < 10 {
			return fmt.Errorf("tema %s precisa de 10 pistas para o lançamento", theme.Theme.ID)
		}
	}
	return nil
}
