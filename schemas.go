package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var tones = map[string]bool{"positive": true, "negative": true, "neutral": true}

// ReviewRequest — отзыв от транспортного уровня.
type ReviewRequest struct {
	Sender     string `json:"sender"`
	SendTime   string `json:"send_time"`
	Payload    string `json:"payload"`
	ReviewText string `json:"review_text"`
	TargetTone string `json:"target_tone"`
}

// Segment — сегмент части ответа для транспортного уровня.
type Segment struct {
	Sender        string `json:"sender"`
	SendTime      string `json:"send_time"`
	SegmentCount  int    `json:"segment_count"`
	SegmentNumber int    `json:"segment_number"`
	Error         bool   `json:"error"`
	Payload       string `json:"payload"`
	ReviewText    string `json:"review_text"`
	TargetTone    string `json:"target_tone"`
}

type Ack struct {
	Status string `json:"status"`
}

type validationError struct{ detail string }

func (e validationError) Error() string { return e.detail }

func fieldError(field, message string) error {
	return validationError{fmt.Sprintf("Поле %s: %s", field, message)}
}

func parseReview(body []byte) (ReviewRequest, error) {
	var r ReviewRequest
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return r, validationError{"Тело запроса должно быть объектом JSON"}
	}
	for _, field := range []string{"sender", "send_time", "payload", "review_text", "target_tone"} {
		if _, ok := raw[field]; !ok {
			return r, fieldError(field, "обязательное поле")
		}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return r, fieldError(typeErr.Field, "неверный тип значения")
		}
		return r, validationError{"Тело запроса должно быть объектом JSON"}
	}

	if n := utf8.RuneCountInString(r.Sender); n < 1 || n > 64 {
		return r, fieldError("sender", "длина должна быть от 1 до 64 символов")
	}
	if !isISOTime(r.SendTime) {
		return r, fieldError("send_time", "send_time должно быть датой и временем в формате ISO 8601")
	}
	if utf8.RuneCountInString(r.ReviewText) > 10000 {
		return r, fieldError("review_text", "не более 10000 символов")
	}
	if !tones[r.TargetTone] {
		return r, fieldError("target_tone", "допустимые значения: positive, negative, neutral")
	}
	if strings.TrimSpace(r.ReviewText) == "" {
		return r, validationError{"Текст отзыва пуст"}
	}
	return r, nil
}

func isISOTime(value string) bool {
	layouts := []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02"}
	for _, layout := range layouts {
		if _, err := time.Parse(layout, value); err == nil {
			return true
		}
	}
	return false
}
