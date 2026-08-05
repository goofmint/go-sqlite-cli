package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type Field struct {
	Key   string
	Value interface{}
}

type Row []Field

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (n int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func (s *safeBuffer) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf.Reset()
}

type Engine struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	stdout    *bufio.Reader
	stderrBuf *safeBuffer
	mu        sync.Mutex
	sentinel  string
}

func NewEngine(dbPath string) (*Engine, error) {
	// Start sqlite3 with -json output mode.
	cmd := exec.Command("sqlite3", "-json", dbPath)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	stderrBuf := &safeBuffer{}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start sqlite3 process: %w", err)
	}

	// Read stderr asynchronously
	go func() {
		_, _ = io.Copy(stderrBuf, stderrPipe)
	}()

	return &Engine{
		cmd:       cmd,
		stdin:     stdin,
		stdout:    bufio.NewReader(stdoutPipe),
		stderrBuf: stderrBuf,
		sentinel:  "___CMD_DONE_987654321___",
	}, nil
}

func (e *Engine) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Close stdin to let the process exit gracefully.
	_ = e.stdin.Close()

	// Wait for process to exit
	err := e.cmd.Wait()
	if err != nil {
		// Ignore exit status 1 since it might be returned if a query failed before closing.
		if !strings.Contains(err.Error(), "exit status 1") {
			return err
		}
	}
	return nil
}

func (e *Engine) Exec(query string) ([]Row, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Reset error buffer
	e.stderrBuf.Reset()

	trimmed := strings.TrimSpace(query)
	if trimmed != "" && !strings.HasSuffix(trimmed, ";") {
		query = query + "\n;"
	}

	// Format sentinel query
	sentinelQuery := fmt.Sprintf("SELECT '%s' AS ___sentinel___;\n", e.sentinel)

	// Write query and sentinel to stdin
	_, err := fmt.Fprintln(e.stdin, query)
	if err != nil {
		return nil, fmt.Errorf("failed to write query: %w", err)
	}
	_, err = fmt.Fprint(e.stdin, sentinelQuery)
	if err != nil {
		return nil, fmt.Errorf("failed to write sentinel: %w", err)
	}

	var outputBuilder strings.Builder
	sentinelJSON := fmt.Sprintf(`[{"___sentinel___":"%s"}]`, e.sentinel)

	for {
		line, err := e.stdout.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to read output: %w", err)
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Check if it is the sentinel line
		if line == sentinelJSON {
			break
		}

		outputBuilder.WriteString(line)
		outputBuilder.WriteByte('\n')
	}

	rawOutput := outputBuilder.String()
	var results []Row
	if strings.TrimSpace(rawOutput) != "" {
		var err error
		results, err = parseConcatenatedJSON(rawOutput)
		if err != nil {
			return nil, fmt.Errorf("failed to parse JSON output: %w (raw: %q)", err, rawOutput)
		}
	}

	// Give a tiny amount of time for stderr to flush, then check if there is any error
	time.Sleep(10 * time.Millisecond)
	if errMsg := e.stderrBuf.String(); errMsg != "" {
		// Clean up error message (strip trailing spaces/newlines)
		return nil, fmt.Errorf("%s", strings.TrimSpace(errMsg))
	}

	return results, nil
}

func parseConcatenatedJSON(jsonStr string) ([]Row, error) {
	dec := json.NewDecoder(strings.NewReader(jsonStr))
	var allRows []Row

	for {
		t, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		delim, ok := t.(json.Delim)
		if !ok || delim != '[' {
			return nil, fmt.Errorf("expected '[', got %v", t)
		}

		for dec.More() {
			// Read '{'
			t, err := dec.Token()
			if err != nil {
				return nil, err
			}
			delim, ok = t.(json.Delim)
			if !ok || delim != '{' {
				return nil, fmt.Errorf("expected '{', got %v", t)
			}

			var row Row
			for dec.More() {
				// Read key
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, fmt.Errorf("expected string key, got %v", keyTok)
				}

				// Read value
				var val interface{}
				err = dec.Decode(&val)
				if err != nil {
					return nil, err
				}

				row = append(row, Field{Key: key, Value: val})
			}

			// Read '}'
			t, err = dec.Token()
			if err != nil {
				return nil, err
			}
			delim, ok = t.(json.Delim)
			if !ok || delim != '}' {
				return nil, fmt.Errorf("expected '}', got %v", t)
			}

			allRows = append(allRows, row)
		}

		// Read ']'
		t, err = dec.Token()
		if err != nil {
			return nil, err
		}
		delim, ok = t.(json.Delim)
		if !ok || delim != ']' {
			return nil, fmt.Errorf("expected ']', got %v", t)
		}
	}

	return allRows, nil
}
