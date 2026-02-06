// CENSOR
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
)

func censorHandler(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}

	err := json.NewDecoder(r.Body).Decode(&body)
	if err != nil {
		log.Printf("Ошибка декодирования JSON: %v", err)
		http.Error(w, "Bad request", 400)
		return
	}

	badWords := []string{"qwerty", "йцукен", "zxvbnm"}
	content := strings.ToLower(body.Content)

	for _, word := range badWords {
		if strings.Contains(content, word) {
			log.Printf("Найдено запрещенное слово: %s", word)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/censor", censorHandler)

	fmt.Println("[*] Censor Service is started on localhost:8083")
	log.Fatal(http.ListenAndServe(":8083", mux))
}
