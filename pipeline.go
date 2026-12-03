package main

// Обработка отзыва: генерация ответа частями и отправка частей сегментами на транспортный уровень.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type transportError struct{ message string }

func (e transportError) Error() string { return e.message }

type pipeline struct {
	transportURL string
	ollamaURL    string
	http         *http.Client
}

func nowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
}

// splitIntoSegments делит текст в UTF-8 на куски по size байт и кодирует каждый в Base64.
// Граница куска может прийтись на середину многобайтного символа:
// транспортный уровень склеивает байты всех сегментов и только потом декодирует текст.
func splitIntoSegments(text string, size int) []string {
	data := []byte(text)
	var segments []string
	for start := 0; start < len(data); start += size {
		end := min(start+size, len(data))
		segments = append(segments, base64.StdEncoding.EncodeToString(data[start:end]))
	}
	return segments
}

// send отправляет один сегмент на транспортный уровень.
func (p *pipeline) send(segment Segment) error {
	body, _ := json.Marshal(segment)
	response, err := p.http.Post(p.transportURL+"/api/v1/segment", "application/json", bytes.NewReader(body))
	if err != nil {
		return transportError{fmt.Sprintf("Транспортный уровень недоступен: %v", err)}
	}
	defer response.Body.Close()
	text, _ := io.ReadAll(response.Body)
	if response.StatusCode >= 400 {
		return transportError{fmt.Sprintf("Транспортный уровень ответил %d: %s", response.StatusCode, text)}
	}
	return nil
}

// sendPart оформляет часть ответа как отдельное сообщение и отправляет её по сегментам.
func (p *pipeline) sendPart(request ReviewRequest, text string, number int) error {
	sendTime := nowISO()
	payloads := splitIntoSegments(text, segmentSize)
	logger.Printf("INFO Часть %d (%s): %d байт, сегментов %d", number, sendTime, len(text), len(payloads))
	for index, payload := range payloads {
		err := p.send(Segment{
			Sender:        request.Sender,
			SendTime:      sendTime,
			SegmentCount:  len(payloads),
			SegmentNumber: index + 1,
			Error:         false,
			Payload:       payload,
			ReviewText:    request.ReviewText,
			TargetTone:    request.TargetTone,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *pipeline) sendError(request ReviewRequest) error {
	return p.send(Segment{
		Sender:        request.Sender,
		SendTime:      nowISO(),
		SegmentCount:  1,
		SegmentNumber: 1,
		Error:         true,
		Payload:       "",
		ReviewText:    request.ReviewText,
		TargetTone:    request.TargetTone,
	})
}

// process выполняет генерацию и отправку; запускается в отдельной горутине после ответа 202.
func (p *pipeline) process(request ReviewRequest) {
	started := time.Now()
	splitter := &partSplitter{sentencesPerPart: partSentences}
	partsSent := 0

	err := generate(p.ollamaURL, request.ReviewText, request.TargetTone, func(fragment string) error {
		for _, part := range splitter.feed(fragment) {
			partsSent++
			if err := p.sendPart(request, part, partsSent); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		if rest := splitter.flush(); rest != "" {
			partsSent++
			err = p.sendPart(request, rest, partsSent)
		}
	}
	if err == nil && partsSent == 0 {
		err = llmError{"модель вернула пустой ответ"}
	}

	var llmErr llmError
	if errors.As(err, &llmErr) {
		logger.Printf("WARNING Ошибка генерации для %s: %v", request.Sender, err)
		if err := p.sendError(request); err != nil {
			logger.Printf("WARNING %v", err)
		}
		return
	}
	if err != nil {
		logger.Printf("WARNING %v", err)
		return
	}
	logger.Printf("INFO Отзыв %s обработан: частей %d, %.1f c", request.Sender, partsSent, time.Since(started).Seconds())
}
