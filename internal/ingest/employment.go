package ingest

import (
	"io"
	"strings"

	"github.com/euroev/evcalc/internal/model"
)

// ParseEmployment reads the annual employment-position forecast file.
// Required columns: country, sector, year, positions.
func ParseEmployment(path string) ([]model.Employment, FileReport, error) {
	const kind = "employment"
	required := []string{"country", "sector", "year", "positions"}
	f, reader, header, report, err := openCSV(path, required)
	if err != nil {
		report.Kind = kind
		return nil, report, err
	}
	defer f.Close()
	report.Kind = kind

	out := make([]model.Employment, 0)
	line := 1
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		line++
		report.Total++
		if err != nil {
			report.Note("line %d: csv error: %v", line, err)
			continue
		}
		if len(row) == 0 {
			report.Note("line %d: empty row", line)
			continue
		}
		country := strings.TrimSpace(safeCell(row, header["country"]))
		sector := strings.TrimSpace(safeCell(row, header["sector"]))
		year, ok1 := parseIntCol(row, header["year"], &report, line)
		positions, ok2 := parseFloatCol(row, header["positions"], &report, line)
		if country == "" || sector == "" {
			report.Note("line %d: missing country or sector", line)
			continue
		}
		if !ok1 || !ok2 {
			continue
		}
		out = append(out, model.Employment{
			Country:   country,
			Sector:    sector,
			Year:      year,
			Positions: positions,
		})
		report.Accepted++
	}
	return out, report, nil
}
