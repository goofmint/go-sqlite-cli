package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func isInputFromPipe() bool {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (stat.Mode() & os.ModeCharDevice) == 0
}

func main() {
	var fileFlag string
	flag.StringVar(&fileFlag, "file", "", "execute SQL from a file (batch mode)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: %s [OPTIONS] [DATABASE] [SQL]\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  %s mydb.db                    Start interactive shell\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s mydb.db \"SELECT * FROM t\"   Execute a single query and exit\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  %s -file script.sql mydb.db    Run batch file and exit\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  echo \"SELECT 1;\" | %s mydb.db  Pipe query and exit\n", os.Args[0])
	}
	flag.Parse()

	args := flag.Args()
	dbPath := ":memory:"
	var query string

	if len(args) > 0 {
		dbPath = args[0]
	}
	if len(args) > 1 {
		query = args[1]
	}

	// Initialize Engine
	engine, err := NewEngine(dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing SQLite engine: %v\n", err)
		os.Exit(1)
	}
	defer engine.Close()

	// 1. If file flag is provided (batch file execution)
	if fileFlag != "" {
		err := executeBatchFile(engine, fileFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error executing file: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// 2. If single query argument is provided
	if query != "" {
		rows, err := engine.Exec(query)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		if len(rows) > 0 {
			fmt.Print(FormatTable(rows))
			fmt.Printf("(%d rows)\n", len(rows))
		}
		return
	}

	// 3. If input is piped (non-interactive batch mode)
	if isInputFromPipe() {
		content, err := io.ReadAll(os.Stdin)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading stdin: %v\n", err)
			os.Exit(1)
		}
		statements, _ := splitSQLStatements(string(content))
		for _, stmt := range statements {
			if stmt == "" {
				continue
			}
			rows, err := engine.Exec(stmt)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
			if len(rows) > 0 {
				fmt.Print(FormatTable(rows))
			}
		}
		return
	}

	// 4. Interactive REPL mode
	RunREPL(engine, dbPath)
}
