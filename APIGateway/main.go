// IPIGATEWAY
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := r.Header.Get("X-Request-ID")
		if reqID == "" {
			reqID = uuid.New().String()
		}
		w.Header().Set("X-Request-ID", reqID)
		rw := &responseWriter{w, http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("[%s] %s %s | Статус: %d | Время: %v", reqID, r.Method, r.URL.String(), rw.statusCode, time.Since(start))
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func getNewsDetail(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	reqID := w.Header().Get("X-Request-ID")

	var wg sync.WaitGroup
	results := make(chan interface{}, 2)

	wg.Add(1)
	go func() {
		defer wg.Done()
		req, _ := http.NewRequest("GET", "http://localhost:8082/news/detail?id="+id, nil)
		req.Header.Set("X-Request-ID", reqID)
		resp, err := http.DefaultClient.Do(req)

		if err != nil || resp.StatusCode != 200 {
			results <- map[string]interface{}{"id": id, "title": "Новость не найдена", "content": ""}
			return
		}
		var n map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&n)
		results <- n
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		req, _ := http.NewRequest("GET", "http://localhost:8081/all?news_id="+id, nil)
		req.Header.Set("X-Request-ID", reqID)
		resp, err := http.DefaultClient.Do(req)

		if err != nil || resp.StatusCode != 200 {
			results <- []interface{}{}
			return
		}
		var c []interface{}
		json.NewDecoder(resp.Body).Decode(&c)
		results <- c
	}()

	wg.Wait()
	close(results)

	finalResponse := make(map[string]interface{})
	for res := range results {
		switch v := res.(type) {
		case map[string]interface{}:
			finalResponse["news"] = v
		case []interface{}:
			finalResponse["comments"] = v
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(finalResponse)
}

func addComment(w http.ResponseWriter, r *http.Request) {
	var body map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid JSON", 400)
		return
	}
	reqID := w.Header().Get("X-Request-ID")
	client := &http.Client{Timeout: 5 * time.Second}

	// 1. Цензура
	cData, _ := json.Marshal(map[string]interface{}{"content": body["content"]})
	cReq, _ := http.NewRequest("POST", "http://localhost:8083/censor", bytes.NewBuffer(cData))
	cReq.Header.Set("X-Request-ID", reqID)
	cReq.Header.Set("Content-Type", "application/json")
	cResp, err := client.Do(cReq)

	if err != nil || cResp.StatusCode != 200 {
		http.Error(w, "Censor blocked or error", 400)
		return
	}

	// 2. Сохранение
	comData, _ := json.Marshal(body)
	comReq, _ := http.NewRequest("POST", "http://localhost:8081/add", bytes.NewBuffer(comData))
	comReq.Header.Set("X-Request-ID", reqID)
	comReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(comReq)

	if err != nil {
		http.Error(w, "Comments service error", 500)
		return
	}
	w.WriteHeader(resp.StatusCode)
}

func main() {
	mux := http.NewServeMux()

	// Регистрация маршрутов
	mux.HandleFunc("/news/detail", getNewsDetail)
	mux.HandleFunc("/news/comment", addComment)

	// Прокси для списка новостей
	mux.HandleFunc("/news", func(w http.ResponseWriter, r *http.Request) {
		reqID := w.Header().Get("X-Request-ID")
		url := fmt.Sprintf("http://localhost:8082/news?%s", r.URL.RawQuery)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("X-Request-ID", reqID)

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "News Service unreachable", 503)
			return
		}
		defer resp.Body.Close()

		var data interface{}
		json.NewDecoder(resp.Body).Decode(&data)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(data)
	})

	server := &http.Server{Addr: ":8080", Handler: loggingMiddleware(mux)}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Println("[*] HTTP server is started on localhost:8080")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[-] Failed to start: %v", err)
		}
	}()

	sig := <-stop
	fmt.Printf("\n[*] HTTP server has been stopped. Reason: got %s\n", sig)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server.Shutdown(ctx)
}
