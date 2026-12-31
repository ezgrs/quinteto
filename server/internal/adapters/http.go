package adapters

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"ezgrs/quinteto/server/internal/gameplay"
)

func NewHTTPHandler(game *gameplay.Service, webDirectory string, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/challenges/today", func(w http.ResponseWriter, r *http.Request) {
		round, err := game.DailyChallenge(game.Today())
		respond(w, round, err)
	})
	mux.HandleFunc("GET /api/v1/challenges/{date}", func(w http.ResponseWriter, r *http.Request) {
		round, err := game.DailyChallenge(r.PathValue("date"))
		respond(w, round, err)
	})
	mux.HandleFunc("POST /api/v1/practice/rounds", func(w http.ResponseWriter, r *http.Request) {
		var request gameplay.PracticeRequest
		if !readRequest(w, r, &request) {
			return
		}
		round, err := game.NewPracticeRound(request)
		respond(w, round, err)
	})
	mux.HandleFunc("POST /api/v1/guesses", func(w http.ResponseWriter, r *http.Request) {
		var request gameplay.GuessRequest
		if !readRequest(w, r, &request) {
			return
		}
		result, err := game.Guess(request)
		respond(w, result, err)
	})
	mux.HandleFunc("POST /api/v1/hints", func(w http.ResponseWriter, r *http.Request) {
		var request gameplay.HintRequest
		if !readRequest(w, r, &request) {
			return
		}
		hint, err := game.Hint(request)
		respond(w, hint, err)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		respond(w, struct {
			Status        string `json:"status"`
			ScheduledDays int    `json:"scheduledDays"`
		}{Status: "ok", ScheduledDays: game.ScheduledDays()}, nil)
	})
	// Keep API dispatch separate from the SPA fallback and retain Go's native method handling.
	static := webHandler(webDirectory)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/healthz" {
			w.Header().Set("Cache-Control", "no-store")
			logged := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			mux.ServeHTTP(logged, r)
			pattern := r.Pattern
			if pattern == "" {
				pattern = "unmatched"
			}
			logger.Info("http.request", "method", r.Method, "route", pattern, "status", logged.status, "duration_ms", time.Since(start).Milliseconds())
			return
		}
		static.ServeHTTP(w, r)
	})
}

func webHandler(directory string) http.Handler {
	if directory == "" {
		return http.NotFoundHandler()
	}
	files := http.FileServer(http.Dir(directory))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Método indisponível.", http.StatusMethodNotAllowed)
			return
		}
		switch {
		case r.URL.Path == "/", r.URL.Path == "/treino", strings.HasPrefix(r.URL.Path, "/desafio/"):
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, filepath.Join(directory, "index.html"))
		case strings.HasPrefix(r.URL.Path, "/assets/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func readRequest[T any](w http.ResponseWriter, r *http.Request, target *T) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Envie uma solicitação em JSON.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	decoder.DisallowUnknownFields()
	var body *T
	if err := decoder.Decode(&body); err != nil || body == nil {
		invalidBody(w, err)
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		invalidBody(w, err)
		return false
	}
	*target = *body
	return true
}

func invalidBody(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "Solicitação muito grande.")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_request", "Solicitação inválida.")
}

func respond(w http.ResponseWriter, data any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, data)
	case errors.Is(err, gameplay.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_request", "Confira os dados e tente de novo.")
	case errors.Is(err, gameplay.ErrArgumentDate):
		writeError(w, http.StatusBadRequest, "invalid_date", "A data do desafio é inválida.")
	case errors.Is(err, gameplay.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Este desafio ou pista não está disponível.")
	case errors.Is(err, gameplay.ErrNoPractice):
		writeError(w, http.StatusServiceUnavailable, "practice_unavailable", "O treino está indisponível. Tente novamente.")
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "Algo deu errado. Tente novamente.")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
