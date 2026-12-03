package main

// Разбиение потока текста на части по несколько предложений.

import (
	"regexp"
	"strings"
)

// конец предложения: знак препинания (возможно, с закрывающей кавычкой или скобкой) и пробел после него
var sentenceEnd = regexp.MustCompile(`[.!?…]+[»")]*[\s\p{Z}]+`)

type partSplitter struct {
	sentencesPerPart int
	buffer           string
	sentences        []string
}

// feed добавляет фрагмент текста и возвращает части, которые уже набрались.
func (s *partSplitter) feed(text string) []string {
	s.buffer += text
	var parts []string
	for {
		match := sentenceEnd.FindStringIndex(s.buffer)
		if match == nil {
			return parts
		}
		sentence := strings.TrimSpace(s.buffer[:match[1]])
		s.buffer = s.buffer[match[1]:]
		if sentence != "" {
			s.sentences = append(s.sentences, sentence)
		}
		if len(s.sentences) == s.sentencesPerPart {
			parts = append(parts, strings.Join(s.sentences, " "))
			s.sentences = nil
		}
	}
}

// flush возвращает остаток текста после окончания генерации.
func (s *partSplitter) flush() string {
	rest := s.sentences
	if tail := strings.TrimSpace(s.buffer); tail != "" {
		rest = append(rest, tail)
	}
	s.sentences, s.buffer = nil, ""
	return strings.Join(rest, " ")
}
