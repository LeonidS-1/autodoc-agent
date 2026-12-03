package main

// Потоковая генерация текста локальной языковой моделью через Ollama.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

type llmError struct{ message string }

func (e llmError) Error() string { return e.message }

// Без общего ограничения времени: ответ модели идёт потоком,
// а ожидание каждого следующего фрагмента ограничено llmTimeout.
var ollamaClient = &http.Client{
	Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: httpTimeout}).DialContext},
}

type chatChunk struct {
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
	Done  bool   `json:"done"`
	Error string `json:"error"`
}

// generate передаёт фрагменты ответа модели в onFragment по мере генерации.
func generate(ollamaURL, review, tone string, onFragment func(string) error) error {
	body, _ := json.Marshal(map[string]any{
		"model":      llmModel,
		"messages":   buildMessages(review, tone),
		"stream":     true,
		"think":      false,
		"keep_alive": llmKeepAlive,
		"options":    generationOptions,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// первый фрагмент может прийти через несколько секунд, пока модель загружается в память
	watchdog := time.AfterFunc(llmTimeout, cancel)
	defer watchdog.Stop()

	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, ollamaURL+"/api/chat", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := ollamaClient.Do(request)
	if err != nil {
		return llmError{fmt.Sprintf("Ollama недоступна: %v", err)}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(response.Body)
		return llmError{fmt.Sprintf("Ollama ответила %d: %s", response.StatusCode, text)}
	}

	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		watchdog.Reset(llmTimeout)
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var chunk chatChunk
		if err := json.Unmarshal(line, &chunk); err != nil {
			return llmError{fmt.Sprintf("некорректный ответ Ollama: %v", err)}
		}
		if chunk.Error != "" {
			return llmError{chunk.Error}
		}
		if chunk.Message.Content != "" {
			if err := onFragment(chunk.Message.Content); err != nil {
				return err
			}
		}
		if chunk.Done {
			return nil
		}
	}
	if err := scanner.Err(); err != nil {
		return llmError{fmt.Sprintf("Ollama недоступна: %v", err)}
	}
	return llmError{"ответ Ollama оборвался"}
}
