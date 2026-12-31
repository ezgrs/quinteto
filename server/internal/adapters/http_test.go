package adapters

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"ezgrs/quinteto/server/internal/gameplay"
)

func fixture(t *testing.T, now func() time.Time, web string) http.Handler {
	t.Helper()
	catalog, err := LoadCatalog("../../../content/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateRelease(); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	return NewHTTPHandler(gameplay.NewService(catalog, now, zone), web, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func hit(t *testing.T, handler http.Handler, method, path string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	if payload != nil {
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			t.Fatal(err)
		}
	}
	request := httptest.NewRequest(method, path, &body)
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func result[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if response.Code != http.StatusOK {
		t.Fatalf("got HTTP %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func launchDay() time.Time {
	return time.Date(2026, 12, 30, 15, 0, 0, 0, time.UTC)
}

func TestDailyReleaseAndPublicView(t *testing.T) {
	now := time.Date(2026, 12, 31, 2, 59, 0, 0, time.UTC)
	handler := fixture(t, func() time.Time { return now }, "")
	current := hit(t, handler, "GET", "/api/v1/challenges/today", nil)
	board := result[gameplay.RoundView](t, current)
	if board.Date != "2026-12-30" || len(board.Clues) != gameplay.CluesPerRound {
		t.Fatalf("unexpected daily board: %+v", board)
	}
	wantBank := map[string]int{"A": 7, "C": 1, "D": 2, "E": 1, "F": 1, "G": 1, "H": 1, "I": 3,
		"M": 2, "N": 1, "O": 3, "R": 4, "U": 2, "V": 1, "Z": 1}
	if !maps.Equal(board.LetterBank, wantBank) {
		t.Fatalf("unexpected daily letter bank: %+v", board.LetterBank)
	}
	first := board.Clues[0]
	if first.ID != "d-2026-12-30-1" || first.Relation != gameplay.Synonym || first.Term != "chuvisco" ||
		first.Context == "" || first.Prompt != "Sinônimo de chuvisco. "+first.Context ||
		first.ExampleWithBlank != "Uma ___ cobriu a cidade no fim da tarde." {
		t.Fatalf("unexpected public clue: %+v", first)
	}
	assertMixedRelations(t, board)
	for _, secret := range []string{`"answer"`, `"explanation"`, "garoa", "úmido", "frio"} {
		if strings.Contains(current.Body.String(), secret) {
			t.Errorf("public view exposed %s", secret)
		}
	}
	tomorrow := "/api/v1/challenges/2026-12-31"
	if future := hit(t, handler, "GET", tomorrow, nil); future.Code != http.StatusNotFound {
		t.Fatalf("future challenge returned %d", future.Code)
	}
	futureGuess := gameplay.GuessRequest{
		ClueRequest: gameplay.ClueRequest{Mode: gameplay.Daily, Date: "2026-12-31", ClueID: "d-2026-12-31-2"},
		Guess:       "fermento",
	}
	if response := hit(t, handler, "POST", "/api/v1/guesses", futureGuess); response.Code != http.StatusNotFound {
		t.Fatalf("future guess returned %d", response.Code)
	}
	now = now.Add(time.Minute)
	published := result[gameplay.RoundView](t, hit(t, handler, "GET", tomorrow, nil))
	if published.Date != "2026-12-31" {
		t.Fatalf("calendar did not roll over at local midnight: %+v", published)
	}
	if previous := hit(t, handler, "GET", "/api/v1/challenges/2026-12-30", nil); previous.Code != http.StatusOK {
		t.Fatalf("dated link stopped working: %d", previous.Code)
	}
}

func TestGuessAndHint(t *testing.T) {
	handler := fixture(t, launchDay, "")
	clue := gameplay.ClueRequest{Mode: gameplay.Daily, Date: "2026-12-30", ClueID: "d-2026-12-30-2-v2"}
	for range 2 {
		hint := result[gameplay.HintResult](t, hit(t, handler, "POST", "/api/v1/hints", gameplay.HintRequest{ClueRequest: clue, Step: 1}))
		if hint.Points != 80 || !slices.Equal(hint.Letters, []gameplay.HintLetter{{Position: 0, Letter: "ú"}}) {
			t.Fatalf("unexpected letter: %+v", hint)
		}
	}
	for _, guess := range []string{"UMIDO", "úmido", "  u\u0301mido  "} {
		result := result[gameplay.GuessResult](t, hit(t, handler, "POST", "/api/v1/guesses",
			gameplay.GuessRequest{ClueRequest: clue, Guess: guess, HintCount: 2}))
		if !result.Correct || result.Points != 60 || result.Answer != "úmido" || result.Explanation == "" {
			t.Fatalf("unexpected result for %q: %+v", guess, result)
		}
	}
	other := clue
	other.ClueID = "d-2026-12-30-1"
	plain := result[gameplay.GuessResult](t, hit(t, handler, "POST", "/api/v1/guesses",
		gameplay.GuessRequest{ClueRequest: other, Guess: "garoa"}))
	if plain.Points != 100 {
		t.Errorf("the hint altered another clue's score: %+v", plain)
	}
	wrong := hit(t, handler, "POST", "/api/v1/guesses", gameplay.GuessRequest{ClueRequest: other, Guess: "tempo"})
	if wrong.Code != http.StatusOK || wrong.Body.String() != "{\"correct\":false,\"points\":0}\n" {
		t.Fatalf("wrong guess exposed extra data: %d %s", wrong.Code, wrong.Body.String())
	}
	replaced := gameplay.GuessRequest{
		ClueRequest: gameplay.ClueRequest{Mode: gameplay.Daily, Date: "2026-12-30", ClueID: "d-2026-12-30-2"},
		Guess:       "nuvem",
	}
	if response := hit(t, handler, "POST", "/api/v1/guesses", replaced); response.Code != http.StatusNotFound {
		t.Fatalf("replaced clue returned %d", response.Code)
	}
	clue.Mode, clue.Date = gameplay.Practice, ""
	if response := hit(t, handler, "POST", "/api/v1/hints", gameplay.HintRequest{ClueRequest: clue, Step: 1}); response.Code != http.StatusNotFound {
		t.Fatalf("training accessed a daily clue: %d", response.Code)
	}
}

func TestSynonymUsesBankCompatibleAnswer(t *testing.T) {
	handler := fixture(t, func() time.Time {
		return time.Date(2027, 1, 25, 15, 0, 0, 0, time.UTC)
	}, "")
	clue := gameplay.ClueRequest{Mode: gameplay.Daily, Date: "2027-01-25", ClueID: "d-2027-01-25-3-v2"}
	guess := result[gameplay.GuessResult](t, hit(t, handler, "POST", "/api/v1/guesses",
		gameplay.GuessRequest{ClueRequest: clue, Guess: "esgotado", HintCount: 7}))
	if !guess.Correct || guess.Points != 10 || guess.Answer != "esgotado" {
		t.Fatalf("unexpected score or canonical spelling: %+v", guess)
	}
	if response := hit(t, handler, "POST", "/api/v1/guesses",
		gameplay.GuessRequest{ClueRequest: clue, Guess: "esgotado", HintCount: 8}); response.Code != http.StatusBadRequest {
		t.Fatalf("guess after full reveal returned %d", response.Code)
	}
	alternate := result[gameplay.GuessResult](t, hit(t, handler, "POST", "/api/v1/guesses",
		gameplay.GuessRequest{ClueRequest: clue, Guess: "estafado"}))
	if alternate.Correct {
		t.Fatal("accepted an alternate that cannot be formed with the answer's letters")
	}
}

func TestProgressiveHintsAreRepeatableAndRevealAtZeroPoints(t *testing.T) {
	handler := fixture(t, launchDay, "")
	clue := gameplay.ClueRequest{Mode: gameplay.Daily, Date: "2026-12-30", ClueID: "d-2026-12-30-1"}
	const answer = "garoa"
	var previous []gameplay.HintLetter
	for index, points := range []int{80, 60, 40, 20, 0} {
		step := index + 1
		request := gameplay.HintRequest{ClueRequest: clue, Step: step}
		response := hit(t, handler, "POST", "/api/v1/hints", request)
		again := hit(t, handler, "POST", "/api/v1/hints", request)
		if again.Code != http.StatusOK || response.Body.String() != again.Body.String() {
			t.Fatalf("repeating step %d returned different hints", step)
		}
		hint := result[gameplay.HintResult](t, response)
		if hint.Step != step || hint.Points != points || len(hint.Letters) != step ||
			!slices.Equal(hint.Letters[:index], previous) || hint.Letters[0].Position != 0 {
			t.Fatalf("unexpected hint for step %d: %+v", step, hint)
		}
		positions := map[int]bool{}
		for _, letter := range hint.Letters {
			if letter.Position < 0 || letter.Position >= len(answer) || positions[letter.Position] ||
				letter.Letter != string(answer[letter.Position]) {
				t.Fatalf("unexpected position or letter: %+v", letter)
			}
			positions[letter.Position] = true
		}
		if step < len(answer) && hint.Revealed != nil {
			t.Fatalf("answer revealed too early at step %d", step)
		}
		if step == len(answer) && (hint.Revealed == nil || hint.Revealed.Answer != answer || hint.Revealed.Explanation == "") {
			t.Fatalf("missing answer at the final step: %+v", hint)
		}
		previous = hint.Letters
	}
	for _, step := range []int{0, len(answer) + 1} {
		if response := hit(t, handler, "POST", "/api/v1/hints", gameplay.HintRequest{ClueRequest: clue, Step: step}); response.Code != http.StatusBadRequest {
			t.Fatalf("invalid step %d returned %d", step, response.Code)
		}
	}
}

func TestDailyLetterBankFoldsCedilla(t *testing.T) {
	handler := fixture(t, func() time.Time {
		return time.Date(2027, 1, 1, 15, 0, 0, 0, time.UTC)
	}, "")
	round := result[gameplay.RoundView](t, hit(t, handler, "GET", "/api/v1/challenges/today", nil))
	if round.LetterBank["C"] != 2 || round.LetterBank["Ç"] != 0 {
		t.Fatalf("expected cedilla to share the C key: %+v", round.LetterBank)
	}
}

func assertMixedRelations(t *testing.T, round gameplay.RoundView) {
	t.Helper()
	relations := map[gameplay.Relation]bool{}
	slots := 0
	for _, clue := range round.Clues {
		relations[clue.Relation] = true
		slots += clue.Length
		if strings.Count(clue.ExampleWithBlank, "___") != 1 {
			t.Fatalf("expected one blank in public clue %s: %q", clue.ID, clue.ExampleWithBlank)
		}
	}
	if len(relations) != 2 || !relations[gameplay.Synonym] || !relations[gameplay.Antonym] {
		t.Fatalf("round should contain both relations: %+v", round)
	}
	letters := 0
	for key, count := range round.LetterBank {
		if len(key) != 1 || key[0] < 'A' || key[0] > 'Z' || count < 1 {
			t.Fatalf("invalid letter bank entry: %q = %d", key, count)
		}
		letters += count
	}
	if slots != letters {
		t.Fatalf("letter bank has %d letters for %d slots", letters, slots)
	}
}

func TestPracticeAvoidsRecentRound(t *testing.T) {
	handler := fixture(t, launchDay, "")
	var recent []gameplay.RoundView
	for range 30 {
		request := gameplay.PracticeRequest{}
		for _, last := range recent {
			request.RecentThemeIDs = append(request.RecentThemeIDs, last.Theme.ID)
			for _, clue := range last.Clues {
				request.RecentClueIDs = append(request.RecentClueIDs, clue.ID)
			}
		}
		response := hit(t, handler, "POST", "/api/v1/practice/rounds", request)
		round := result[gameplay.RoundView](t, response)
		if round.Mode != gameplay.Practice || round.Date != "" || len(round.Clues) != gameplay.CluesPerRound {
			t.Fatalf("invalid practice round: %+v", round)
		}
		assertMixedRelations(t, round)
		seen := map[string]bool{}
		for _, last := range recent {
			if round.Theme.ID == last.Theme.ID {
				t.Fatalf("recent theme repeated: %s", round.Theme.ID)
			}
			for _, clue := range last.Clues {
				seen[clue.ID] = true
			}
		}
		for _, clue := range round.Clues {
			if seen[clue.ID] {
				t.Fatalf("clue repeated: %s", clue.ID)
			}
			seen[clue.ID] = true
		}
		recent = append([]gameplay.RoundView{round}, recent...)
		if len(recent) > 2 {
			recent = recent[:2]
		}
	}
}

func TestStaticRouterKeepsCatalogPrivate(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<p>Aplicação</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := fixture(t, launchDay, dir)
	for _, path := range []string{"/", "/treino", "/desafio/2026-12-30"} {
		response := hit(t, handler, "GET", path, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Aplicação") {
			t.Errorf("%s returned %d: %s", path, response.Code, response.Body.String())
		}
	}
	for _, path := range []string{"/content/catalog.json", "/api/v1/unknown"} {
		if response := hit(t, handler, "GET", path, nil); response.Code != http.StatusNotFound {
			t.Errorf("%s returned %d", path, response.Code)
		}
	}
}
