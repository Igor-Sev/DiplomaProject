// COMMENTS
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/jackc/pgx/v4/pgxpool"
)

type Comment struct {
	ID       int    `json:"id"`
	NewsID   int    `json:"news_id"`
	ParentID *int   `json:"parent_id"`
	Content  string `json:"content"`
}

var db *pgxpool.Pool

// 1. Метод добавления комментария
func addComment(w http.ResponseWriter, r *http.Request) {
	var c Comment
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, "Bad request", 400)
		return
	}

	_, err := db.Exec(context.Background(),
		"INSERT INTO comments (news_id, parent_id, content) VALUES ($1, $2, $3)",
		c.NewsID, c.ParentID, c.Content)

	if err != nil {
		http.Error(w, "DB Error", 500)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// 2. Метод получения всех комментариев к новости
func getComments(w http.ResponseWriter, r *http.Request) {
	newsID, _ := strconv.Atoi(r.URL.Query().Get("news_id"))
	rows, err := db.Query(context.Background(),
		"SELECT id, news_id, parent_id, content FROM comments WHERE news_id = $1",
		newsID)
	if err != nil {
		http.Error(w, "DB Error", 500)
		return
	}
	defer rows.Close()

	var res []Comment
	for rows.Next() {
		var c Comment
		rows.Scan(&c.ID, &c.NewsID, &c.ParentID, &c.Content)
		res = append(res, c)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func main() {
	dsn := "postgres://postgres:2808@localhost:5432/comments_db"
	var err error

	db, err = pgxpool.Connect(context.Background(), dsn)
	if err != nil {
		log.Fatalf("Не удалось подключиться к базе: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/add", addComment)
	mux.HandleFunc("/all", getComments)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		fmt.Println("[*] HTTP server is started on localhost:8081")
		if err := http.ListenAndServe(":8081", mux); err != nil {
			log.Printf("Server error: %v", err)
		}
	}()

	<-stop
	fmt.Println("[*] Comments Service stopped.")
	db.Close()
}
