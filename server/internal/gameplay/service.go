package gameplay

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"
)

var (
	ErrInvalidInput = errors.New("invalid input")
	ErrArgumentDate = errors.New("invalid date")
	ErrNotFound     = errors.New("round or clue not found")
	ErrNoPractice   = errors.New("no practice round available")
)

type Mode string

const (
	Daily    Mode = "daily"
	Practice Mode = "practice"
)

type Repository interface {
	Challenge(date string) (Challenge, bool)
	PracticeThemes() []PracticeTheme
	PracticeClue(id string) (Clue, bool)
}

type Service struct {
	catalog Repository
	now     func() time.Time
	zone    *time.Location
}

func NewService(catalog Repository, now func() time.Time, zone *time.Location) *Service {
	return &Service{catalog: catalog, now: now, zone: zone}
}

type ClueView struct {
	ID               string   `json:"id"`
	Prompt           string   `json:"prompt"`
	Relation         Relation `json:"relation"`
	Term             string   `json:"term"`
	Context          string   `json:"context"`
	ExampleWithBlank string   `json:"exampleWithBlank"`
	Length           int      `json:"length"`
}

type RoundView struct {
	ID            string         `json:"id"`
	Mode          Mode           `json:"mode"`
	Date          string         `json:"date,omitempty"`
	Theme         Theme          `json:"theme"`
	Clues         []ClueView     `json:"clues"`
	LetterBank    map[string]int `json:"letterBank"`
	PointsPerClue int            `json:"pointsPerClue"`
	HintPenalty   int            `json:"hintPenalty"`
	MinHintPoints int            `json:"minHintPoints"`
}

func viewOf(id string, mode Mode, date string, theme Theme, clues []Clue) RoundView {
	view := RoundView{
		ID: id, Mode: mode, Date: date, Theme: theme,
		PointsPerClue: PointsPerClue, HintPenalty: HintPenalty,
		MinHintPoints: MinHintPoints,
		Clues:         make([]ClueView, 0, len(clues)),
		LetterBank:    make(map[string]int),
	}
	for _, clue := range clues {
		for letter, count := range LetterCounts(clue.Answer) {
			view.LetterBank[letter] += count
		}
		view.Clues = append(view.Clues, ClueView{
			ID: clue.ID, Prompt: clue.Relation.Label() + " de " + clue.Term + ". " + clue.Context,
			Relation: clue.Relation, Term: clue.Term, Context: clue.Context,
			ExampleWithBlank: clue.ExampleWithBlank, Length: clue.Length(),
		})
	}
	return view
}

func (s *Service) Today() string {
	return s.now().In(s.zone).Format(time.DateOnly)
}

func (s *Service) DailyChallenge(date string) (RoundView, error) {
	challenge, err := s.publishedChallenge(date)
	if err != nil {
		return RoundView{}, err
	}
	return viewOf(date, Daily, date, challenge.Theme, challenge.Clues), nil
}

func (s *Service) publishedChallenge(date string) (Challenge, error) {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return Challenge{}, ErrArgumentDate
	}
	if date > s.Today() {
		return Challenge{}, ErrNotFound
	}
	challenge, ok := s.catalog.Challenge(date)
	if !ok {
		return Challenge{}, ErrNotFound
	}
	return challenge, nil
}

type PracticeRequest struct {
	RecentThemeIDs []string `json:"recentThemeIds"`
	RecentClueIDs  []string `json:"recentClueIds"`
}

func (s *Service) NewPracticeRound(request PracticeRequest) (RoundView, error) {
	if len(request.RecentThemeIDs) > 2 || len(request.RecentClueIDs) > 2*CluesPerRound {
		return RoundView{}, ErrInvalidInput
	}
	var eligible []PracticeTheme
	for _, theme := range s.catalog.PracticeThemes() {
		if slices.Contains(request.RecentThemeIDs, theme.Theme.ID) {
			continue
		}
		var available []Clue
		for _, clue := range theme.Clues {
			if !slices.Contains(request.RecentClueIDs, clue.ID) {
				available = append(available, clue)
			}
		}
		if len(available) >= CluesPerRound && HasBothRelations(available) {
			eligible = append(eligible, PracticeTheme{Theme: theme.Theme, Clues: available})
		}
	}
	if len(eligible) == 0 {
		return RoundView{}, ErrNoPractice
	}
	selected := eligible[rand.IntN(len(eligible))]
	rand.Shuffle(len(selected.Clues), func(i, j int) {
		selected.Clues[i], selected.Clues[j] = selected.Clues[j], selected.Clues[i]
	})
	clues := selected.Clues[:CluesPerRound]
	if !HasBothRelations(clues) {
		for _, clue := range selected.Clues[CluesPerRound:] {
			if clue.Relation != clues[0].Relation {
				clues[CluesPerRound-1] = clue
				break
			}
		}
	}
	round := PracticeRound{
		ID:    "treino-" + strconv.FormatUint(rand.Uint64(), 36),
		Theme: selected.Theme,
		Clues: clues,
	}
	return viewOf(round.ID, Practice, "", round.Theme, round.Clues), nil
}

type ClueRequest struct {
	Mode   Mode   `json:"mode"`
	Date   string `json:"date,omitempty"`
	ClueID string `json:"clueId"`
}

type GuessRequest struct {
	ClueRequest
	Guess     string `json:"guess"`
	HintCount int    `json:"hintCount"`
}

type GuessResult struct {
	Correct     bool   `json:"correct"`
	Answer      string `json:"answer,omitempty"`
	Explanation string `json:"explanation,omitempty"`
	Points      int    `json:"points"`
}

func (s *Service) Guess(request GuessRequest) (GuessResult, error) {
	clue, err := s.findClue(request.ClueRequest)
	if err != nil {
		return GuessResult{}, err
	}
	normalized := NormalizeAnswer(request.Guess)
	if len(normalized) != clue.Length() || request.HintCount < 0 || request.HintCount >= clue.Length() {
		return GuessResult{}, ErrInvalidInput
	}
	if !clue.Accepts(normalized) {
		return GuessResult{}, nil
	}
	return GuessResult{Correct: true, Answer: clue.Answer, Explanation: clue.Explanation, Points: pointsFor(request.HintCount)}, nil
}

type HintRequest struct {
	ClueRequest
	Step int `json:"step"`
}

type RevealedAnswer struct {
	Answer      string `json:"answer"`
	Explanation string `json:"explanation"`
}

type HintResult struct {
	Step     int             `json:"step"`
	Letters  []HintLetter    `json:"letters"`
	Points   int             `json:"points"`
	Revealed *RevealedAnswer `json:"revealed,omitempty"`
}

func (s *Service) Hint(request HintRequest) (HintResult, error) {
	clue, err := s.findClue(request.ClueRequest)
	if err != nil {
		return HintResult{}, err
	}
	letters := clue.hintLetters()
	if request.Step < 1 || request.Step > len(letters) {
		return HintResult{}, ErrInvalidInput
	}
	result := HintResult{Step: request.Step, Letters: letters[:request.Step]}
	if request.Step == len(letters) {
		result.Revealed = &RevealedAnswer{Answer: clue.Answer, Explanation: clue.Explanation}
	} else {
		result.Points = pointsFor(request.Step)
	}
	return result, nil
}

func (s *Service) findClue(request ClueRequest) (Clue, error) {
	if request.ClueID == "" {
		return Clue{}, ErrInvalidInput
	}
	switch request.Mode {
	case Daily:
		challenge, err := s.publishedChallenge(request.Date)
		if err != nil {
			return Clue{}, err
		}
		for _, clue := range challenge.Clues {
			if clue.ID == request.ClueID {
				return clue, nil
			}
		}
	case Practice:
		if request.Date != "" {
			return Clue{}, ErrInvalidInput
		}
		if clue, ok := s.catalog.PracticeClue(request.ClueID); ok {
			return clue, nil
		}
	default:
		return Clue{}, ErrInvalidInput
	}
	return Clue{}, ErrNotFound
}

func (s *Service) ScheduledDays() int {
	date := s.now().In(s.zone)
	for days := 0; ; days++ {
		if _, ok := s.catalog.Challenge(date.AddDate(0, 0, days).Format(time.DateOnly)); !ok {
			return days
		}
	}
}
