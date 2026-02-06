package main

import (
	"strings"
	"testing"
)

func TestCensorLogic(t *testing.T) {
	badWords := []string{"qwerty", "йцукен", "zxvbnm"}

	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"Чистый текст", "Привет, как дела?", false},
		{"Запрещенное слово", "Тут есть qwerty", true},
		{"Регистр", "ЙЦУКЕН тут", true},
		{"Смешанный текст", "Это zxvbnm проверка", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := false
			content := strings.ToLower(tt.content)
			for _, word := range badWords {
				if strings.Contains(content, word) {
					got = true
					break
				}
			}
			if got != tt.want {
				t.Errorf("Ошибка в тесте %s: получили %v, хотели %v", tt.name, got, tt.want)
			}
		})
	}
}
