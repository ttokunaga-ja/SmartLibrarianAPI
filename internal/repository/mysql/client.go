package mysql

import (
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Book represents the books table in MySQL
type Book struct {
	ID                   uint      `gorm:"primaryKey" json:"id"`
	Title                string    `json:"title"`
	Author               string    `json:"author"`
	Publisher            string    `json:"publisher"`
	Price                int       `json:"price"`
	ISBN                 string    `gorm:"uniqueIndex" json:"isbn"`
	DescriptionSummary   string    `gorm:"column:description_summary;type:text" json:"description_summary,omitempty"`
	DescriptionTechnical string    `gorm:"column:description_technical;type:text" json:"description_technical,omitempty"`
	DescriptionUsecase   string    `gorm:"column:description_usecase;type:text" json:"description_usecase,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// BookDescriptionColumns represents description columns stored separately
type BookDescriptionColumns struct {
	Summary   string `json:"summary,omitempty"`
	Technical string `json:"technical,omitempty"`
	Usecase   string `json:"usecase,omitempty"`
}

// Client represents the MySQL database client
type Client struct {
	db *gorm.DB
}

// NewMySQLClient creates and returns a new MySQL client instance
// dsn format: "user:password@tcp(host:port)/dbname?charset=utf8mb4&parseTime=True&loc=Local"
func NewMySQLClient(dsn string) (*Client, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MySQL: %w", err)
	}

	return &Client{db: db}, nil
}

// GetDB returns the underlying gorm.DB instance
func (c *Client) GetDB() *gorm.DB {
	return c.db
}

// Close closes the database connection
func (c *Client) Close() error {
	sqlDB, err := c.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get SQL DB: %w", err)
	}
	return sqlDB.Close()
}

// GetBookByID fetches a book by its ID
func (c *Client) GetBookByID(id uint) (*Book, error) {
	var book Book
	result := c.db.First(&book, id)
	if result.Error != nil {
		return nil, result.Error
	}
	return &book, nil
}

// GetBooksWithEmptyDescription fetches books where any of the description columns are null or empty
func (c *Client) GetBooksWithEmptyDescription() ([]Book, error) {
	var books []Book
	result := c.db.Where("(description_summary IS NULL OR description_summary = '') AND (description_technical IS NULL OR description_technical = '') AND (description_usecase IS NULL OR description_usecase = '')").Find(&books)
	if result.Error != nil {
		return nil, result.Error
	}
	return books, nil
}

// GetAllBooks fetches all books from the database
func (c *Client) GetAllBooks() ([]Book, error) {
	var books []Book
	result := c.db.Find(&books)
	if result.Error != nil {
		return nil, result.Error
	}
	return books, nil
}

// UpdateBookDescription updates the description columns for a book
func (c *Client) UpdateBookDescription(id uint, desc BookDescriptionColumns) error {
	updates := map[string]interface{}{
		"description_summary":   desc.Summary,
		"description_technical": desc.Technical,
		"description_usecase":   desc.Usecase,
	}
	result := c.db.Where("id = ?", id).Model(&Book{}).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	return nil
}

// CreateBook creates a new book record
func (c *Client) CreateBook(book *Book) error {
	result := c.db.Create(book)
	return result.Error
}

// UpdateBook updates an existing book record
func (c *Client) UpdateBook(book *Book) error {
	result := c.db.Save(book)
	return result.Error
}
