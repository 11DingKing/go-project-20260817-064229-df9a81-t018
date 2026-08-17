package ingest

import (
	"io"
	"strings"

	"github.com/euroev/evcalc/internal/model"
)

// ParseRegistrations reads the monthly new-vehicle registration file.
// Required columns: country, powertrain, year, month, count.
func ParseRegistrations(path string) ([]model.Registration, FileReport, error) {
	const kind = "registrations"
	required := []string{"country", "powertrain", "year", "month", "count"}
	f, reader, header, report, err := openCSV(path, required)
	if err != nil {
		report.Kind = kind
		return nil, report, err
	}
	defer f.Close()
	report.Kind = kind

	out := make([]model.Registration, 0)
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
		powertrain := strings.TrimSpace(safeCell(row, header["powertrain"]))
		year, ok1 := parseIntCol(row, header["year"], &report, line)
		month, ok2 := parseIntCol(row, header["month"], &report, line)
		count, ok3 := parseFloatCol(row, header["count"], &report, line)
		if country == "" || powertrain == "" {
			report.Note("line %d: missing country or powertrain", line)
			continue
		}
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		if month < 1 || month > 12 {
			report.Note("line %d: month %d out of range", line, month)
			continue
		}
		out = append(out, model.Registration{
			Country:    country,
			Powertrain: model.PowertrainType(powertrain),
			Year:       year,
			Month:      month,
			Count:      count,
		})
		report.Accepted++
	}
	return out, report, nil
}
