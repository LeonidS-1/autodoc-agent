package main

import (
	"bufio"
	"os"
	"strings"
	"time"
)

const (
	llmModel = "gemma4:e4b"
	// сколько модель остаётся в памяти после запроса, чтобы следующий ответ не ждал её загрузки
	llmKeepAlive = "30m"
	// сколько ждать очередного фрагмента ответа модели
	llmTimeout = 60 * time.Second

	// X — размер сегмента в байтах (до кодирования в Base64)
	segmentSize = 256
	// число предложений в одной части ответа
	partSentences = 3

	httpTimeout = 5 * time.Second
)

type Config struct {
	Host         string
	Port         string
	TransportURL string
	OllamaURL    string
}

func loadConfig() Config {
	loadDotEnv(".env")
	return Config{
		Host:         env("HOST", "0.0.0.0"),
		Port:         env("PORT", "8002"),
		TransportURL: strings.TrimRight(env("TRANSPORT_URL", "http://localhost:8001"), "/"),
		OllamaURL:    strings.TrimRight(env("OLLAMA_URL", "http://localhost:11434"), "/"),
	}
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

// loadDotEnv читает переменные из файла .env; переменные окружения имеют приоритет.
func loadDotEnv(path string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			os.Setenv(key, value)
		}
	}
}
