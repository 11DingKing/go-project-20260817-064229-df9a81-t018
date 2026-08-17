package ingest

import (
	"io"
	"strconv"
	"strings"

	"github.com/euroev/evcalc/internal/model"
)

// ParseInvestment reads the battery and parts investment project file.
// Required columns: country, project_type, year, amount_eur.
// Optional column: capacity_gwh.
func ParseInvestment(path string) ([]model.Investment, FileReport, error) {
	const kind = "investment"
	required := []string{"country", "project_type", "year", "amount_eur"}
	f, reader, header, report, err := openCSV(path, required)
	if err != nil {
		report.Kind = kind
		return nil, report, err
	}
	defer f.Close()
	report.Kind = kind

	capIdx, hasCap := header["capacity_gwh"]
	out := make([]model.Investment, 0)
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
		projectType := strings.TrimSpace(safeCell(row, header["project_type"]))
		year, ok1 := parseIntCol(row, header["year"], &report, line)
		amount, ok2 := parseFloatCol(row, header["amount_eur"], &report, line)
		if country == "" || projectType == "" {
			report.Note("line %d: missing country or project_type", line)
			continue
		}
		if !ok1 || !ok2 {
			continue
		}
		var cap float64
		if hasCap {
			if s := strings.TrimSpace(safeCell(row, capIdx)); s != "" {
				if v, perr := strconv.ParseFloat(s, 64); perr == nil {
					cap = v
				}
				// capacity is optional: a parse error is ignored, not a skip.
			}
		}
		out = append(out, model.Investment{
			Country:     country,
			ProjectType: projectType,
			Year:        year,
			AmountEUR:   amount,
			CapacityGWh: cap,
		})
		report.Accepted++
	}
	return out, report, nil
}
