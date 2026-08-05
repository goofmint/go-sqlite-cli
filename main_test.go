package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitSQLStatements(t *testing.T) {
	tests := []struct {
		name         string
		sql          string
		expected     []string
		hasTrailing  bool
	}{
		{
			name: "simple statements",
			sql:  "SELECT 1; SELECT 2;",
			expected: []string{
				"SELECT 1",
				"SELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "semicolon inside single quotes",
			sql:  "SELECT 'abc;def'; SELECT 2;",
			expected: []string{
				"SELECT 'abc;def'",
				"SELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "semicolon inside double quotes",
			sql:  "SELECT \"abc;def\"; SELECT 2;",
			expected: []string{
				"SELECT \"abc;def\"",
				"SELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "escaped single quotes inside string literal",
			sql:  "SELECT 'it''s a semicolon;'; SELECT 2;",
			expected: []string{
				"SELECT 'it''s a semicolon;'",
				"SELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "line comment with semicolon",
			sql:  "SELECT 1; -- comment; with semicolon\nSELECT 2;",
			expected: []string{
				"SELECT 1",
				"-- comment; with semicolon\nSELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "block comment with semicolon",
			sql:  "SELECT 1; /* comment; with semicolon */ SELECT 2;",
			expected: []string{
				"SELECT 1",
				"/* comment; with semicolon */ SELECT 2",
			},
			hasTrailing: false,
		},
		{
			name: "trailing incomplete statement",
			sql:  "SELECT 1; SELECT 2",
			expected: []string{
				"SELECT 1",
				"SELECT 2",
			},
			hasTrailing: true,
		},
		{
			name: "empty inputs",
			sql:  "   ;   ;  ",
			expected: []string{
				"",
				"",
			},
			hasTrailing: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotTrailing := splitSQLStatements(tt.sql)
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("splitSQLStatements() got = %q, expected %q", got, tt.expected)
			}
			if gotTrailing != tt.hasTrailing {
				t.Errorf("splitSQLStatements() gotTrailing = %v, expected %v", gotTrailing, tt.hasTrailing)
			}
		})
	}
}

func TestParseConcatenatedJSON(t *testing.T) {
	jsonStr := `[{"id":1,"name":"Alice","is_admin":true}][{"id":2,"name":"Bob","is_admin":false,"meta":null}]`
	rows, err := parseConcatenatedJSON(jsonStr)
	if err != nil {
		t.Fatalf("parseConcatenatedJSON failed: %v", err)
	}

	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}

	// Verify order of row 1 fields
	r1 := rows[0]
	if len(r1) != 3 {
		t.Fatalf("expected 3 fields in row 1, got %d", len(r1))
	}
	expectedR1 := []Field{
		{Key: "id", Value: 1.0}, // floats are parsed for numbers
		{Key: "name", Value: "Alice"},
		{Key: "is_admin", Value: true},
	}
	if !reflect.DeepEqual(r1, Row(expectedR1)) {
		t.Errorf("row 1 got = %+v, expected %+v", r1, expectedR1)
	}

	// Verify order of row 2 fields
	r2 := rows[1]
	if len(r2) != 4 {
		t.Fatalf("expected 4 fields in row 2, got %d", len(r2))
	}
	expectedR2 := []Field{
		{Key: "id", Value: 2.0},
		{Key: "name", Value: "Bob"},
		{Key: "is_admin", Value: false},
		{Key: "meta", Value: nil},
	}
	if !reflect.DeepEqual(r2, Row(expectedR2)) {
		t.Errorf("row 2 got = %+v, expected %+v", r2, expectedR2)
	}
}

func TestFormatTable(t *testing.T) {
	rows := []Row{
		{
			{Key: "id", Value: 1.0},
			{Key: "name", Value: "Alice"},
			{Key: "日本語", Value: "テスト"},
		},
		{
			{Key: "id", Value: 2.0},
			{Key: "name", Value: "Bob"},
			{Key: "日本語", Value: "おはよ"},
		},
	}

	table := FormatTable(rows)
	expectedLines := []string{
		"+----+-------+--------+",
		"| id | name  | 日本語 |",
		"+----+-------+--------+",
		"| 1  | Alice | テスト |",
		"| 2  | Bob   | おはよ |",
		"+----+-------+--------+",
	}

	for _, line := range expectedLines {
		if !strings.Contains(table, line) {
			t.Errorf("expected table to contain %q, but got:\n%s", line, table)
		}
	}
}

func TestEngineIntegration(t *testing.T) {
	// Start an in-memory database
	engine, err := NewEngine(":memory:")
	if err != nil {
		t.Fatalf("failed to create engine: %v", err)
	}
	defer engine.Close()

	// 1. Create table
	_, err = engine.Exec("CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, salary REAL);")
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}

	// 2. Insert data
	_, err = engine.Exec("INSERT INTO users (name, salary) VALUES ('Alice', 50000.50);")
	if err != nil {
		t.Fatalf("failed to insert Alice: %v", err)
	}
	_, err = engine.Exec("INSERT INTO users (name, salary) VALUES ('Bob', 60000.00);")
	if err != nil {
		t.Fatalf("failed to insert Bob: %v", err)
	}

	// 3. Select data and verify
	rows, err := engine.Exec("SELECT * FROM users ORDER BY id;")
	if err != nil {
		t.Fatalf("failed to select: %v", err)
	}

	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}

	// Row 1
	if rows[0][0].Key != "id" || rows[0][0].Value != 1.0 {
		t.Errorf("unexpected field: %+v", rows[0][0])
	}
	if rows[0][1].Key != "name" || rows[0][1].Value != "Alice" {
		t.Errorf("unexpected field: %+v", rows[0][1])
	}
	if rows[0][2].Key != "salary" || rows[0][2].Value != 50000.50 {
		t.Errorf("unexpected field: %+v", rows[0][2])
	}

	// 4. Test Syntax Error Handling
	_, err = engine.Exec("SELECT * FROM non_existent;")
	if err == nil {
		t.Fatal("expected syntax error, got nil")
	}
	if !strings.Contains(err.Error(), "no such table: non_existent") {
		t.Errorf("expected error message to contain 'no such table', got %q", err.Error())
	}
}
