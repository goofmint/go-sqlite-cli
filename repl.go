package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

func RunREPL(engine *Engine, dbPath string) {
	fmt.Println("SQLite CLI Go (No-library version)")
	fmt.Printf("Database: %s\n", dbPath)
	fmt.Println("Type \".help\" for help.")

	reader := bufio.NewReader(os.Stdin)
	var sqlBuffer strings.Builder

	for {
		// Determine the prompt
		prompt := "sqlite> "
		if sqlBuffer.Len() > 0 {
			prompt = "   ...> "
		}

		fmt.Print(prompt)
		_ = os.Stdout.Sync()

		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				fmt.Println() // Print a clean newline on Ctrl+D
				break
			}
			fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
			continue
		}

		trimmed := strings.TrimSpace(line)

		// Handle dot commands
		if strings.HasPrefix(trimmed, ".") {
			if sqlBuffer.Len() > 0 {
				fmt.Fprintln(os.Stderr, "Error: cannot run dot commands in a multi-line statement.")
				sqlBuffer.Reset()
				continue
			}
			if handleDotCommand(engine, trimmed) {
				break // Exit command was executed
			}
			continue
		}

		// Append to buffer
		sqlBuffer.WriteString(line)

		// Check if the current buffer contains completed statements
		bufferStr := sqlBuffer.String()
		statements, complete := checkAndSplitStatements(bufferStr)
		if complete {
			for _, stmt := range statements {
				if stmt == "" {
					continue
				}
				rows, err := engine.Exec(stmt)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Error: %v\n", err)
					continue
				}
				if len(rows) > 0 {
					fmt.Print(FormatTable(rows))
					fmt.Printf("(%d rows)\n\n", len(rows))
				}
			}
			sqlBuffer.Reset()
		}
	}
}

func handleDotCommand(engine *Engine, line string) bool {
	parts := strings.Fields(line)
	if len(parts) == 0 {
		return false
	}

	cmd := parts[0]
	args := parts[1:]

	switch cmd {
	case ".exit", ".quit":
		return true

	case ".help":
		fmt.Println("Supported dot-commands:")
		fmt.Println("  .databases             List names and files of attached databases")
		fmt.Println("  .exit                  Exit this program")
		fmt.Println("  .help                  Show this message")
		fmt.Println("  .mode table            Set output mode to table (default and only supported mode)")
		fmt.Println("  .read FILENAME         Execute SQL in FILENAME")
		fmt.Println("  .schema ?PATTERN?      Show the CREATE statements matching PATTERN")
		fmt.Println("  .tables                List names of tables")

	case ".tables":
		query := "SELECT name AS name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name;"
		rows, err := engine.Exec(query)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		} else {
			fmt.Print(FormatTable(rows))
		}

	case ".schema":
		var query string
		if len(args) > 0 {
			query = fmt.Sprintf("SELECT sql AS 'Create Statement' FROM sqlite_master WHERE type IN ('table','view','index','trigger') AND name LIKE '%s' ORDER BY name;", args[0])
		} else {
			query = "SELECT sql AS 'Create Statement' FROM sqlite_master WHERE type IN ('table','view','index','trigger') ORDER BY name;"
		}
		rows, err := engine.Exec(query)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		} else {
			fmt.Print(FormatTable(rows))
		}

	case ".databases":
		rows, err := engine.Exec("PRAGMA database_list;")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		} else {
			fmt.Print(FormatTable(rows))
		}

	case ".mode":
		if len(args) > 0 && args[0] == "table" {
			fmt.Println("Output mode set to: table")
		} else {
			fmt.Println("Error: only 'table' output mode is supported.")
		}

	case ".read":
		if len(args) == 0 {
			fmt.Fprintln(os.Stderr, "Error: missing filename")
			return false
		}
		filename := args[0]
		err := executeBatchFile(engine, filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error executing file: %v\n", err)
		}

	default:
		fmt.Fprintf(os.Stderr, "Error: unknown command or invalid arguments: %q. Enter \".help\" for help.\n", cmd)
	}

	return false
}

func executeBatchFile(engine *Engine, filename string) error {
	content, err := os.ReadFile(filename)
	if err != nil {
		return err
	}

	statements, _ := splitSQLStatements(string(content))
	for _, stmt := range statements {
		if stmt == "" {
			continue
		}
		// Print query being executed for clarity
		fmt.Printf("Executing: %s;\n", stmt)
		rows, err := engine.Exec(stmt)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			continue
		}
		if len(rows) > 0 {
			fmt.Print(FormatTable(rows))
			fmt.Printf("(%d rows)\n\n", len(rows))
		}
	}
	return nil
}

func checkAndSplitStatements(sql string) ([]string, bool) {
	statements, hasTrailing := splitSQLStatements(sql)
	// If hasTrailing is true, it means there is an incomplete statement at the end (no semicolon).
	return statements, !hasTrailing
}

func splitSQLStatements(sql string) ([]string, bool) {
	var statements []string
	var current strings.Builder
	inSingleQuote := false
	inDoubleQuote := false
	inLineComment := false
	inBlockComment := false

	runes := []rune(sql)
	hasTrailing := false

	for i := 0; i < len(runes); i++ {
		r := runes[i]

		if inLineComment {
			if r == '\n' {
				inLineComment = false
			}
			current.WriteRune(r)
			continue
		}
		if inBlockComment {
			if r == '/' && i > 0 && runes[i-1] == '*' {
				inBlockComment = false
			}
			current.WriteRune(r)
			continue
		}
		if inSingleQuote {
			if r == '\'' {
				if i+1 < len(runes) && runes[i+1] == '\'' {
					current.WriteRune('\'')
					current.WriteRune('\'')
					i++
					continue
				}
				inSingleQuote = false
			}
			current.WriteRune(r)
			continue
		}
		if inDoubleQuote {
			if r == '"' {
				inDoubleQuote = false
			}
			current.WriteRune(r)
			continue
		}

		// Check comments
		if r == '-' && i+1 < len(runes) && runes[i+1] == '-' {
			inLineComment = true
			current.WriteRune(r)
			current.WriteRune('-')
			i++
			continue
		}
		if r == '/' && i+1 < len(runes) && runes[i+1] == '*' {
			inBlockComment = true
			current.WriteRune(r)
			current.WriteRune('*')
			i++
			continue
		}

		// Quotes
		if r == '\'' {
			inSingleQuote = true
			current.WriteRune(r)
			continue
		}
		if r == '"' {
			inDoubleQuote = true
			current.WriteRune(r)
			continue
		}

		// Semicolon split
		if r == ';' {
			statements = append(statements, strings.TrimSpace(current.String()))
			current.Reset()
			continue
		}

		current.WriteRune(r)
	}

	rem := strings.TrimSpace(current.String())
	if rem != "" {
		statements = append(statements, rem)
		hasTrailing = true
	} else {
		hasTrailing = false
	}

	return statements, hasTrailing
}
