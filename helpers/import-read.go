package helpers

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxImportBytes   = 5 << 20
	maxImportRows    = 10_000
	maxImportColumns = 200
)

type ImportTable struct {
	Header []string
	Rows   [][]string
}

func ReadImport(data []byte) (ImportTable, string) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return ImportTable{}, "We couldn't read this file, Save it as a CSV (UTF-8) and try again"
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = importDelimiter(data)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	var table ImportTable
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ImportTable{}, "This file isn't a valid CSV"
		}
		row := cleanRow(record)
		if len(row) == 0 {
			continue
		}
		if len(row) > maxImportColumns {
			return ImportTable{}, "Files can have up to 200 columns"
		}
		if table.Header == nil {
			table.Header = row
			continue
		}
		if len(table.Rows) == maxImportRows {
			return ImportTable{}, "Files can have up to 10,000 responses"
		}
		table.Rows = append(table.Rows, row)
	}
	if len(table.Rows) == 0 {
		return ImportTable{}, "This file has no responses, The first row should be the questions"
	}
	table.nameColumns()
	return table, ""
}

func (t *ImportTable) nameColumns() {
	for _, row := range t.Rows {
		for len(t.Header) < len(row) {
			t.Header = append(t.Header, "")
		}
	}
	for i, name := range t.Header {
		if name == "" {
			t.Header[i] = "Column " + strconv.Itoa(i+1)
		}
	}
}

func (t ImportTable) Cell(row, column int) string {
	if column >= len(t.Rows[row]) {
		return ""
	}
	return t.Rows[row][column]
}

func (t ImportTable) Values(column int) []string {
	var values []string
	for i := range t.Rows {
		if v := t.Cell(i, column); v != "" {
			values = append(values, v)
		}
	}
	return values
}

func cleanRow(record []string) []string {
	row := make([]string, len(record))
	last := 0
	for i, cell := range record {
		row[i] = cleanCell(cell)
		if row[i] != "" {
			last = i + 1
		}
	}
	return row[:last]
}

func cleanCell(cell string) string {
	cell = strings.TrimSpace(cell)
	if len(cell) > 1 && cell[0] == '\'' && strings.ContainsRune("=+-@", rune(cell[1])) {
		return cell[1:]
	}
	return cell
}

func importDelimiter(data []byte) rune {
	data = bytes.TrimLeft(data, " \r\n")
	counts := map[rune]int{}
	quoted := false
	for _, b := range data {
		if b == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if b == '\n' {
			break
		}
		if slices.Contains([]byte(",;\t"), b) {
			counts[rune(b)]++
		}
	}
	best := ','
	for _, d := range []rune{';', '\t'} {
		if counts[d] > counts[best] {
			best = d
		}
	}
	return best
}
