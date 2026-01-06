-- Create books table with JSON column for storing LLM-generated descriptions
CREATE TABLE IF NOT EXISTS books (
  id INT PRIMARY KEY AUTO_INCREMENT,
  title VARCHAR(255) NOT NULL,
  author VARCHAR(255) NOT NULL,
  publisher VARCHAR(255),
  price INT NOT NULL,
  isbn VARCHAR(20) UNIQUE,
  description_summary TEXT,
  description_technical TEXT,
  description_usecase TEXT,
  created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  INDEX idx_title (title),
  INDEX idx_author (author),
  INDEX idx_isbn (isbn)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Insert initial seed data
-- Book 1: ID=6, "初めてのJavaScript"
INSERT INTO books (id, title, author, publisher, price, isbn) 
VALUES (
  6,
  '初めてのJavaScript',
  'シェリー パワーズ',
  'オライリージャパン',
  2730,
  '4873113229'
);

-- Book 2: ID=9, "Javaの絵本 増補改訂版"
INSERT INTO books (id, title, author, publisher, price, isbn) 
VALUES (
  9,
  'Javaの絵本 増補改訂版',
  '(株)アンク',
  '翔泳社',
  1659,
  '9784798108377'
);
