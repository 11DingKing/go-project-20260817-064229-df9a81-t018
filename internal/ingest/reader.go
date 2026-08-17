// Package ingest parses the three raw input CSV files into typed records,
// recording per-file acceptance statistics and the reasons any rows were
// skipped. Parsing is strict about required columns but lenient about rows:
// a malformed row is recorded and skipped so a single bad line never aborts
// ingestion of the whole file.
package ingest

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// FileReport summarises the result of parsing one input file.
type FileReport struct {
	Path     string   `json:"path"`
	Kind     string   `json:"kind"`
	Total    int      `json:"total"`
	Accepted int      `json:"accepted"`
	Skipped  int      `json:"skipped"`
	Empty    bool     `json:"empty"`
	Reasons  []string `json:"reasons"`
}

// Note records a skip reason for a row.
func (r *FileReport) Note(format string, args ...any) {
	r.Reasons = append(r.Reasons, fmt.Sprintf(format, args...))
	r.Skipped++
}

// openCSV opens a file and returns a csv reader plus a column index map. It
// reports whether the file is empty and which required columns are missing.
// On error the returned file is already closed; on success the caller owns the
// file and must close it once the reader is drained.
func openCSV(path string, required []string) (f *os.File, reader *csv.Reader, header map[string]int, report FileReport, err error) {
	report = FileReport{Path: path}
	f, err = os.Open(path)
	if err != nil {
		return nil, nil, nil, report, fmt.Errorf("open %q: %w", path, err)
	}
	reader = csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	headerRow, err := reader.Read()
	if err == io.EOF {
		report.Empty = true
		_ = f.Close()
		return nil, nil, nil, report, fmt.Errorf("empty file %q", path)
	}
	if err != nil {
		_ = f.Close()
		return nil, nil, nil, report, fmt.Errorf("read header %q: %w", path, err)
	}
	header = make(map[string]int, len(headerRow))
	for i, h := range headerRow {
		header[strings.TrimSpace(strings.ToLower(h))] = i
	}
	var missing []string
	for _, col := range required {
		if _, ok := header[col]; !ok {
			missing = append(missing, col)
		}
	}
	if len(missing) > 0 {
		_ = f.Close()
		return nil, nil, nil, report, fmt.Errorf("missing required columns %v in %q", missing, path)
	}
	return f, reader, header, report, nil
}

func safeCell(row []string, idx int) string {
	if idx >= 0 && idx < len(row) {
		return row[idx]
	}
	return ""
}

func parseIntCol(row []string, idx int, report *FileReport, line int) (int, bool) {
	s := strings.TrimSpace(safeCell(row, idx))
	if s == "" {
		report.Note("line %d: missing integer value", line)
		return 0, false
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		report.Note("line %d: invalid integer %q", line, s)
		return 0, false
	}
	return v, true
}

func parseFloatCol(row []string, idx int, report *FileReport, line int) (float64, bool) {
	s := strings.TrimSpace(safeCell(row, idx))
	if s == "" {
		report.Note("line %d: missing numeric value", line)
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		report.Note("line %d: invalid number %q", line, s)
		return 0, false
	}
	return v, true
}
