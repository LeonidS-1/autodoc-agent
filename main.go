// Агентный уровень: переписывает отзыв в заданной тональности локальной языковой моделью,
// делит ответ на части по 3 предложения, части — на сегменты по X байт и отправляет их на транспортный уровень.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"unicode/utf8"
)

const specPath = "openapi/agent.yaml"

var logger = log.New(&timestampWriter{os.Stdout}, "", 0)

func main() {
	cfg := loadConfig()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	p := &pipeline{
		transportURL: cfg.TransportURL,
		ollamaURL:    cfg.OllamaURL,
		http:         &http.Client{Timeout: httpTimeout},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/process", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		review, err := parseReview(body)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"detail": err.Error()})
			return
		}
		logger.Printf("INFO Отзыв от %s: %d символов, тональность %s",
			review.Sender, utf8.RuneCountInString(review.ReviewText), review.TargetTone)
		// генерация идёт в отдельной горутине, транспортный уровень сразу получает 202
		go p.process(review)
		writeJSON(w, http.StatusAccepted, Ack{Status: "accepted"})
	})
	registerDocs(mux, "Агентный уровень")

	server := &http.Server{Addr: net.JoinHostPort(cfg.Host, cfg.Port), Handler: mux}
	go func() {
		<-ctx.Done()
		server.Shutdown(context.Background())
	}()

	logger.Printf("INFO Агентный уровень запущен на http://%s, модель %s", server.Addr, llmModel)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatalf("ERROR %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}
