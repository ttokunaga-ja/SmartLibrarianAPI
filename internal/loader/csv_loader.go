package loader

import (
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"strconv"

	"book-rag-agent/internal/repository/mysql"
)

// LoadBooksFromCSV reads the CSV file and returns a slice of Book structs
func LoadBooksFromCSV(filePath string) ([]mysql.Book, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open CSV file: %w", err)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to read CSV: %w", err)
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("CSV file is empty")
	}

	var books []mysql.Book

	// Skip header row (index 0)
	for i, record := range records[1:] {
		if len(record) < 5 {
			log.Printf("⚠️  Skipping row %d: insufficient columns\n", i+2)
			continue
		}

		// Parse ID
		id, err := strconv.ParseUint(record[0], 10, 32)
		if err != nil {
			log.Printf("⚠️  Skipping row %d: invalid ID: %v\n", i+2, err)
			continue
		}

		// Extract fields (assuming CSV format: ID, Author, Title, Publisher, Price, ISBN)
		book := mysql.Book{
			ID:        uint(id),
			Author:    record[1],
			Title:     record[2],
			Publisher: record[3],
			ISBN:      record[5], // ISBN is at index 5
		}

		// Parse price
		price, err := strconv.Atoi(record[4])
		if err != nil {
			log.Printf("⚠️  Row %d: invalid price, setting to 0\n", i+2)
			price = 0
		}
		book.Price = price

		// description columns are nil/empty (will be filled by ingestion pipeline)
		books = append(books, book)
	}

	log.Printf("✅ Successfully loaded %d books from CSV\n", len(books))
	return books, nil
}

// InsertBooksIntoMySQL inserts books from CSV into MySQL, skipping duplicates
func InsertBooksIntoMySQL(mysqlRepo *mysql.Client, books []mysql.Book) error {
	if len(books) == 0 {
		log.Println("⚠️  No books to insert")
		return nil
	}

	successCount := 0
	skipCount := 0

	for _, book := range books {
		// Check if book already exists
		existing, err := mysqlRepo.GetBookByID(book.ID)
		if err == nil && existing != nil {
			log.Printf("⏭️  Skipping book %d (already exists): %s\n", book.ID, book.Title)
			skipCount++
			continue
		}

		// Insert new book
		if err := mysqlRepo.CreateBook(&book); err != nil {
			log.Printf("⚠️  Failed to insert book %d: %v\n", book.ID, err)
			continue
		}

		log.Printf("✓ Inserted book %d: %s by %s (¥%d)\n", book.ID, book.Title, book.Author, book.Price)
		successCount++
	}

	log.Printf("\n📊 Insert Summary: %d inserted, %d skipped (duplicates)\n", successCount, skipCount)
	return nil
}

// GetBookCount returns the number of books in the database
func GetBookCount(mysqlRepo *mysql.Client) (int, error) {
	books, err := mysqlRepo.GetAllBooks()
	if err != nil {
		return 0, err
	}
	return len(books), nil
}
