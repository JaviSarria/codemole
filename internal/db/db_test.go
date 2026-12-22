package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestInitCreatesSchemaSeedsOnceAndPreservesPopulatedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "symbols.db")
	db, err := Init(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var foreignKeys, languages, symbols int
	if err := db.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM languages").Scan(&languages); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&symbols); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 || languages != 3 || symbols == 0 {
		t.Fatalf("schema/seed state: foreign_keys=%d languages=%d symbols=%d", foreignKeys, languages, symbols)
	}
	var indexCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_skip_lang'").Scan(&indexCount); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatal("language lookup index missing")
	}
	if _, err := db.Exec("INSERT INTO skip_symbols(language_id,category_id,symbol) VALUES(999999,999999,'invalid')"); err == nil {
		t.Fatal("foreign key violation was accepted")
	}
	var languageID, categoryID int64
	if err := db.QueryRow("SELECT id FROM languages WHERE name='java'").Scan(&languageID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT id FROM skip_categories WHERE name='keywords'").Scan(&categoryID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO skip_symbols(language_id,category_id,symbol) VALUES(?,?,?)", languageID, categoryID, "String"); err == nil {
		t.Fatal("duplicate language/symbol pair was accepted")
	}
	fkRows, err := db.Query("PRAGMA foreign_key_list(skip_symbols)")
	if err != nil {
		t.Fatal(err)
	}
	cascades := 0
	for fkRows.Next() {
		var id, seq int
		var table, from, to, onUpdate, onDelete, match string
		if err := fkRows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
			t.Fatal(err)
		}
		if onDelete == "CASCADE" && onUpdate == "CASCADE" {
			cascades++
		}
	}
	if err := fkRows.Close(); err != nil {
		t.Fatal(err)
	}
	if cascades != 2 {
		t.Fatalf("foreign key cascades = %d, want 2", cascades)
	}
	java, err := LoadSkipSymbols(db, "java")
	if err != nil {
		t.Fatal(err)
	}
	python, err := LoadSkipSymbols(db, "python")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := java["String"]; !ok {
		t.Fatal("Java defaults missing String")
	}
	if _, ok := python["String"]; ok {
		t.Fatal("Java symbol leaked into Python set")
	}
	goSymbols, err := LoadSkipSymbols(db, "go")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := goSymbols["CompareAndSwap"]; !ok {
		t.Fatal("Go defaults missing CompareAndSwap")
	}
	if _, err := db.Exec(`INSERT INTO skip_symbols(language_id,category_id,symbol) SELECT l.id,c.id,'customKeep' FROM languages l,skip_categories c WHERE l.name='java' AND c.name='keywords'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Init(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	java, err = LoadSkipSymbols(db, "java")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := java["customKeep"]; !ok {
		t.Fatal("user symbol was not preserved")
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&symbols); err != nil {
		t.Fatal(err)
	}
	if symbols == 0 {
		t.Fatal("populated database was reseeded destructively")
	}
}

func TestSeedMatchesRustCatalogueCountsAndCategoryAssignments(t *testing.T) {
	db, err := Init(filepath.Join(t.TempDir(), "symbols.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	want := map[string]map[string]int{
		"java":   {"keywords": 18, "stdlib_constructors": 52, "object_methods": 9, "string_methods": 28, "collection_methods": 28, "stream_functional": 30, "io_methods": 14, "math_methods": 15, "number_parsing": 15, "system_thread": 15, "reflection": 7, "builder_pattern": 13, "datetime_methods": 22, "logging": 13, "framework_helpers": 29, "enum_methods": 3},
		"python": {"keywords": 32, "stdlib_constructors": 58, "io_methods": 6, "collection_methods": 25, "string_methods": 32, "object_methods": 6, "framework_helpers": 14},
		"go":     {"keywords": 14, "stdlib_constructors": 15, "io_methods": 32, "logging": 24, "string_methods": 28, "number_parsing": 12, "datetime_methods": 16, "math_methods": 15, "system_thread": 19, "framework_helpers": 27},
	}
	var categoryCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_categories").Scan(&categoryCount); err != nil {
		t.Fatal(err)
	}
	if categoryCount != 16 {
		t.Fatalf("seeded category count = %d, want 16", categoryCount)
	}
	var totalSymbols int
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&totalSymbols); err != nil {
		t.Fatal(err)
	}
	if totalSymbols != 686 {
		t.Fatalf("seeded unique symbol count = %d, want 686", totalSymbols)
	}
	for language, categories := range want {
		var total int
		for category, count := range categories {
			var got int
			err := db.QueryRow(`SELECT COUNT(*) FROM skip_symbols s JOIN languages l ON l.id=s.language_id JOIN skip_categories c ON c.id=s.category_id WHERE l.name=? AND c.name=?`, language, category).Scan(&got)
			if err != nil {
				t.Fatal(err)
			}
			if got != count {
				t.Errorf("%s/%s count = %d, want %d", language, category, got, count)
			}
			total += got
		}
		var actual int
		if err := db.QueryRow(`SELECT COUNT(*) FROM skip_symbols s JOIN languages l ON l.id=s.language_id WHERE l.name=?`, language).Scan(&actual); err != nil {
			t.Fatal(err)
		}
		if actual != total {
			t.Errorf("%s total = %d, want %d", language, actual, total)
		}
	}
	for _, tc := range []struct{ language, category, symbol string }{
		{"java", "stdlib_constructors", "StringBuilder"}, {"java", "enum_methods", "getDeclaringClass"},
		{"python", "string_methods", "casefold"}, {"python", "framework_helpers", "Depends"},
		{"go", "system_thread", "CompareAndSwap"}, {"go", "logging", "Fatalf"},
	} {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM skip_symbols s JOIN languages l ON l.id=s.language_id JOIN skip_categories c ON c.id=s.category_id WHERE l.name=? AND c.name=? AND s.symbol=?`, tc.language, tc.category, tc.symbol).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("missing category membership %s/%s/%s", tc.language, tc.category, tc.symbol)
		}
	}
}

func TestInitPreservesExistingUserEditsAndDoesNotReseedPopulatedDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy", "symbols.db")
	db, err := Init(path)
	if err != nil {
		t.Fatal(err)
	}
	var before int
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM skip_symbols WHERE language_id=(SELECT id FROM languages WHERE name='java') AND symbol='StringBuilder'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO skip_symbols(language_id,category_id,symbol) SELECT l.id,c.id,'UserOnly' FROM languages l,skip_categories c WHERE l.name='java' AND c.name='keywords'`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Init(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var after int
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("reopen changed populated row count: before %d after %d", before, after)
	}
	java, err := LoadSkipSymbols(db, "java")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := java["StringBuilder"]; ok {
		t.Fatal("deleted user edit was reseeded")
	}
	if _, ok := java["UserOnly"]; !ok {
		t.Fatal("user-added symbol was lost")
	}
}

func TestInitOpensExistingCompatibleDatabaseWithoutReseeding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing", "symbols.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE languages(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
CREATE TABLE skip_categories(id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL UNIQUE);
CREATE TABLE skip_symbols(id INTEGER PRIMARY KEY AUTOINCREMENT, language_id INTEGER NOT NULL REFERENCES languages(id) ON DELETE CASCADE ON UPDATE CASCADE, category_id INTEGER NOT NULL REFERENCES skip_categories(id) ON DELETE CASCADE ON UPDATE CASCADE, symbol TEXT NOT NULL, UNIQUE(language_id,symbol));
CREATE INDEX idx_skip_lang ON skip_symbols(language_id);
INSERT INTO languages(name) VALUES('java'); INSERT INTO skip_categories(name) VALUES('keywords');
INSERT INTO skip_symbols(language_id,category_id,symbol) VALUES(1,1,'legacyUserSymbol');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Init(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM skip_symbols").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("existing database was changed or seeded: got %d symbols, want 1", count)
	}
	symbols, err := LoadSkipSymbols(db, "java")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := symbols["legacyUserSymbol"]; !ok {
		t.Fatal("legacy user symbol not loaded")
	}
}

func TestInitReportsFilesystemErrors(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(filepath.Join(file, "symbols.db")); err == nil {
		t.Fatal("expected parent directory error")
	}
}
