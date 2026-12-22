// Package db provides the persistent skip-symbol registry used by analysis.
package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Init(path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("database path is empty")
	}
	if parent := filepath.Dir(path); parent != "." {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory %q: %w", parent, err)
		}
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", path, err)
	}
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %q: %w", path, err)
	}
	if _, err = db.Exec(`CREATE TABLE IF NOT EXISTS languages(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS skip_categories(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS skip_symbols(id INTEGER PRIMARY KEY AUTOINCREMENT, language_id INTEGER NOT NULL REFERENCES languages(id) ON DELETE CASCADE ON UPDATE CASCADE, category_id INTEGER NOT NULL REFERENCES skip_categories(id) ON DELETE CASCADE ON UPDATE CASCADE, symbol TEXT NOT NULL, UNIQUE(language_id, symbol));
CREATE INDEX IF NOT EXISTS idx_skip_lang ON skip_symbols(language_id);`); err != nil {
		db.Close()
		return nil, fmt.Errorf("initialize database schema: %w", err)
	}
	var count int
	if err = db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&count); err != nil {
		db.Close()
		return nil, fmt.Errorf("check skip-symbol seed state: %w", err)
	}
	if count == 0 {
		if err = seed(db); err != nil {
			db.Close()
			return nil, fmt.Errorf("seed default skip-symbols: %w", err)
		}
	}
	return db, nil
}

func LoadSkipSymbols(db *sql.DB, language string) (map[string]struct{}, error) {
	rows, err := db.Query(`SELECT s.symbol FROM skip_symbols s JOIN languages l ON l.id=s.language_id WHERE l.name=?`, language)
	if err != nil {
		return nil, fmt.Errorf("load skip-symbols for %q: %w", language, err)
	}
	defer rows.Close()
	result := make(map[string]struct{})
	for rows.Next() {
		var symbol string
		if err := rows.Scan(&symbol); err != nil {
			return nil, fmt.Errorf("read skip-symbol: %w", err)
		}
		result[symbol] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read skip-symbols: %w", err)
	}
	return result, nil
}

// Defaults are intentionally seeded only into an empty symbol table. Existing
// databases remain authoritative so user-managed additions and deletions persist.
func seed(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, lang := range []string{"java", "python", "go"} {
		if _, err := tx.Exec("INSERT OR IGNORE INTO languages(name) VALUES (?)", lang); err != nil {
			return err
		}
	}
	categories := make(map[string]struct{})
	for _, group := range defaultSeed {
		categories[group.category] = struct{}{}
	}
	for _, category := range []string{"keywords", "stdlib_constructors", "object_methods", "string_methods", "collection_methods", "stream_functional", "io_methods", "math_methods", "number_parsing", "system_thread", "logging", "framework_helpers", "builder_pattern", "datetime_methods", "reflection", "enum_methods"} {
		if _, present := categories[category]; !present {
			return fmt.Errorf("missing default category %q", category)
		}
		if _, err := tx.Exec("INSERT OR IGNORE INTO skip_categories(name) VALUES (?)", category); err != nil {
			return err
		}
	}
	for _, group := range defaultSeed {
		var languageID int64
		if err := tx.QueryRow("SELECT id FROM languages WHERE name=?", group.language).Scan(&languageID); err != nil {
			return err
		}
		var categoryID int64
		if err := tx.QueryRow("SELECT id FROM skip_categories WHERE name=?", group.category).Scan(&categoryID); err != nil {
			return err
		}
		for _, symbol := range group.symbols {
			if _, err := tx.Exec("INSERT OR IGNORE INTO skip_symbols(language_id,category_id,symbol) VALUES(?,?,?)", languageID, categoryID, symbol); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

type seedGroup struct {
	language, category string
	symbols            []string
}
