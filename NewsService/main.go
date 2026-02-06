// NEWSERVICE
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv" // Добавлено для конвертации ID
	"syscall"
	"time"

	"github.com/jackc/pgx/v4/pgxpool"
	"github.com/mmcdole/gofeed"
)

// Структура новости (Этап 1)
type News struct {
	ID      int    `json:"id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Link    string `json:"link"`
}

var db *pgxpool.Pool

// Воркер для парсинга RSS
func fetchRSS() {
	fp := gofeed.NewParser()
	for {
		feed, err := fp.ParseURL("https://www.vedomosti.ru/rss/news")
		if err == nil && feed != nil {
			for _, item := range feed.Items {
				db.Exec(context.Background(),
					"INSERT INTO posts (title, content, link) VALUES ($1, $2, $3) ON CONFLICT (link) DO NOTHING",
					item.Title, item.Description, item.Link)
			}
		}
		time.Sleep(2 * time.Minute)
	}
}

// Получение списка новостей (Этап 5/8)
func getNewsList(w http.ResponseWriter, r *http.Request) {
	s := "%" + r.URL.Query().Get("s") + "%"
	rows, err := db.Query(context.Background(), "SELECT id, title FROM posts WHERE title ILIKE $1 LIMIT 10", s)
	if err != nil {
		http.Error(w, "DB Error", 500)
		return
	}
	defer rows.Close()

	var news []map[string]interface{}
	for rows.Next() {
		var id int
		var title string
		rows.Scan(&id, &title)
		news = append(news, map[string]interface{}{"id": id, "title": title})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"news":       news,
		"pagination": map[string]int{"current_page": 1, "total_pages": 10},
	})
}

// Получение одной новости (для Агрегации в Gateway)
func getNewsByID(w http.ResponseWriter, r *http.Request) {
	idStr := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		http.Error(w, "Invalid ID", 400)
		return
	}

	var n News
	err = db.QueryRow(context.Background(),
		"SELECT id, title, content, link FROM posts WHERE id = $1", id).
		Scan(&n.ID, &n.Title, &n.Content, &n.Link)

	if err != nil {
		http.Error(w, "News not found", 404)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(n)
}

func main() {
	dsn := "postgres://postgres:2808@localhost:5432/news_db"
	var err error

	// Подключение к БД
	db, err = pgxpool.Connect(context.Background(), dsn)
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}

	go fetchRSS()

	mux := http.NewServeMux()
	mux.HandleFunc("/news", getNewsList)
	mux.HandleFunc("/news/detail", getNewsByID)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Println("[*] HTTP server is started on localhost:8082")
		if err := http.ListenAndServe(":8082", mux); err != nil {
			log.Fatal(err)
		}
	}()

	<-stop
	fmt.Println("[*] News Service has been stopped.")
	db.Close()
}
