package main

import (
	"fmt"
	"strings"
)

func stringWidth(s string) int {
	w := 0
	for _, r := range s {
		if r > 127 {
			// East Asian Width approximation
			if (r >= 0x1100 && r <= 0x115F) ||
				(r >= 0x2E80 && r <= 0xA4CF) ||
				(r >= 0xAC00 && r <= 0xD7A3) ||
				(r >= 0xF900 && r <= 0xFAFF) ||
				(r >= 0xFE10 && r <= 0xFE19) ||
				(r >= 0xFE30 && r <= 0xFE6F) ||
				(r >= 0xFF00 && r <= 0xFF60) ||
				(r >= 0xFFE0 && r <= 0xFFE6) {
				w += 2
			} else {
				w += 1
			}
		} else {
			w += 1
		}
	}
	return w
}

func padString(s string, width int, leftAlign bool) string {
	w := stringWidth(s)
	if w >= width {
		return s
	}
	padding := strings.Repeat(" ", width-w)
	if leftAlign {
		return s + padding
	}
	return padding + s
}

func formatVal(val interface{}) string {
	if val == nil {
		return "NULL"
	}
	switch v := val.(type) {
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		if v == float64(int64(v)) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%g", v)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func FormatTable(rows []Row) string {
	if len(rows) == 0 {
		return "0 rows returned\n"
	}

	var headers []string
	for _, field := range rows[0] {
		headers = append(headers, field.Key)
	}

	colWidths := make(map[string]int)
	for _, h := range headers {
		colWidths[h] = stringWidth(h)
	}

	type rowStrings []string
	var formattedRows []rowStrings

	for _, r := range rows {
		var fRow rowStrings
		fieldMap := make(map[string]string)
		for _, f := range r {
			strVal := formatVal(f.Value)
			fieldMap[f.Key] = strVal
		}

		for _, h := range headers {
			strVal := fieldMap[h]
			fRow = append(fRow, strVal)
			w := stringWidth(strVal)
			if w > colWidths[h] {
				colWidths[h] = w
			}
		}
		formattedRows = append(formattedRows, fRow)
	}

	var sb strings.Builder

	writeSeparator := func() {
		sb.WriteString("+")
		for _, h := range headers {
			sb.WriteString(strings.Repeat("-", colWidths[h]+2))
			sb.WriteString("+")
		}
		sb.WriteString("\n")
	}

	writeSeparator()

	// Header line
	sb.WriteString("|")
	for _, h := range headers {
		sb.WriteString(" ")
		sb.WriteString(padString(h, colWidths[h], true))
		sb.WriteString(" |")
	}
	sb.WriteString("\n")

	writeSeparator()

	// Data rows
	for _, fRow := range formattedRows {
		sb.WriteString("|")
		for i, val := range fRow {
			sb.WriteString(" ")
			sb.WriteString(padString(val, colWidths[headers[i]], true))
			sb.WriteString(" |")
		}
		sb.WriteString("\n")
	}

	writeSeparator()

	return sb.String()
}
