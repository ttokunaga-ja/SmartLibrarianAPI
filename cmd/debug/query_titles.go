//go:build ignore
// +build ignore

package main

import (
	"book-rag-agent/internal/repository/mysql"
	"fmt"
	"os"
)

func main() {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
			"bookuser", "bookpass", "127.0.0.1", "3306", "book_db")
	}
	c, err := mysql.NewMySQLClient(dsn)
	if err != nil {
		panic(err)
	}
	defer c.Close()
	db := c.GetDB()
	var books []mysql.Book
	db.Where("title LIKE ?", "%JavaScript%").Find(&books)
	fmt.Printf("Found %d books with 'JavaScript' in title\n", len(books))
	for i, b := range books {
		if i >= 5 {
			break
		}
		fmt.Printf("- %d: %s (ID=%d)\n", i+1, b.Title, b.ID)
	}
}
