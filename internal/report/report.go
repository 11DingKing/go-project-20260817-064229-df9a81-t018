// Package report renders the final measurement report: a country comparison
// table, per-country trend charts and a machine-readable summary. Output is
// fully deterministic: countries and years are always emitted in sorted order
// and floats are formatted with fixed precision.
package report

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/ingest"
	"github.com/euroev/evcalc/internal/model"
)

// WriteReport writes report.md and summary.csv into outDir and returns the
// paths written.
func WriteReport(outDir string, results []model.CountryResult, reports []ingest.FileReport, cfg config.Config) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("create outdir: %w", err)
	}
	results = sortedResults(results)

	var written []string
	mdPath := filepath.Join(outDir, "report.md")
	if err := writeMarkdown(mdPath, results, reports, cfg); err != nil {
		return written, err
	}
	written = append(written, mdPath)

	csvPath := filepath.Join(outDir, "summary.csv")
	if err := writeSummaryCSV(csvPath, results); err != nil {
		return written, err
	}
	written = append(written, csvPath)
	return written, nil
}

func writeMarkdown(path string, results []model.CountryResult, reports []ingest.FileReport, cfg config.Config) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	defer w.Flush()

	fmt.Fprintln(w, "# European EV Transition Quantitative Report")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Configuration")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- Time window: %d–%d\n", cfg.StartYear, cfg.EndYear)
	fmt.Fprintf(w, "- Country scope: %s\n", scopeLabel(cfg.Countries))
	fmt.Fprintf(w, "- Outlier factor: %s\n", strconv.FormatFloat(cfg.OutlierFactor, 'f', 2, 64))
	fmt.Fprintf(w, "- Stress weights (normalised): ICE decline %s, EV lag %s, investment gap %s\n",
		formatPct(cfg.StressWeights.ICEDecline), formatPct(cfg.StressWeights.EVLag), formatPct(cfg.StressWeights.InvestmentGap))
	fmt.Fprintln(w)

	fmt.Fprintln(w, "## Input Processing Summary")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| File | Total | Accepted | Skipped | Notes |")
	fmt.Fprintln(w, "|------|-------|----------|---------|-------|")
	for _, r := range reports {
		notes := "ok"
		if r.Empty {
			notes = "empty file (skipped)"
		}
		if len(r.Reasons) > 0 {
			notes = strings.Join(r.Reasons, "; ")
		}
		if len(notes) > 80 {
			notes = notes[:77] + "..."
		}
		fmt.Fprintf(w, "| %s | %d | %d | %d | %s |\n", r.Kind, r.Total, r.Accepted, r.Skipped, notes)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "## Country Comparison")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "| Country | BEV Pen. Start | BEV Pen. End | BEV CAGR | Emp. Net Δ | Investment (M€) | Stress Index |")
	fmt.Fprintln(w, "|---------|---------------|--------------|----------|------------|-----------------|--------------|")
	for _, r := range results {
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s | %s | %s |\n",
			r.Country,
			formatPct(r.BEVPenetrationStart),
			formatPct(r.BEVPenetrationEnd),
			formatPct(r.CAGRBEV),
			formatNum(r.EmploymentNetChange),
			formatMillion(r.InvestmentTotalEUR),
			formatFixed(r.StressIndex, 2),
		)
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "## Per-Country Trends")
	fmt.Fprintln(w)
	for _, r := range results {
		fmt.Fprintf(w, "### %s\n\n", r.Country)
		years := make([]string, 0, len(r.Series))
		pen := make([]float64, 0, len(r.Series))
		emp := make([]float64, 0, len(r.Series))
		for _, p := range r.Series {
			years = append(years, strconv.Itoa(p.Year))
			pen = append(pen, p.BEVPenetration*100)
			emp = append(emp, p.EmploymentTotal)
		}
		fmt.Fprint(w, barChart("BEV penetration (%) by year", years, pen, 100, 40))
		fmt.Fprintln(w)
		fmt.Fprint(w, barChart("Total employment by year", years, emp, 0, 40))
		fmt.Fprintln(w)
	}

	fmt.Fprintln(w, "## Notes")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "- All figures derived from local input files only.")
	fmt.Fprintln(w, "- Same inputs always produce identical output (deterministic).")
	fmt.Fprintln(w, "- BEV CAGR uses BEV registration counts from start to end year; non-positive bases report 0.")
	return nil
}

func writeSummaryCSV(path string, results []model.CountryResult) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %q: %w", path, err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	header := []string{
		"country", "bev_penetration_start", "bev_penetration_end",
		"cagr_bev", "employment_net_change", "investment_total_eur", "stress_index",
	}
	if err := w.Write(header); err != nil {
		return err
	}
	for _, r := range results {
		row := []string{
			r.Country,
			formatFixed(r.BEVPenetrationStart, 6),
			formatFixed(r.BEVPenetrationEnd, 6),
			formatFixed(r.CAGRBEV, 6),
			formatFixed(r.EmploymentNetChange, 2),
			formatFixed(r.InvestmentTotalEUR, 2),
			formatFixed(r.StressIndex, 4),
		}
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}

func sortedResults(in []model.CountryResult) []model.CountryResult {
	out := append([]model.CountryResult(nil), in...)
	sort.Slice(out, func(i, j int) bool { return out[i].Country < out[j].Country })
	return out
}

func scopeLabel(countries []string) string {
	for _, c := range countries {
		if strings.EqualFold(c, "all") {
			return "all"
		}
	}
	return strings.Join(countries, ", ")
}

func formatPct(v float64) string {
	return strconv.FormatFloat(v*100, 'f', 2, 64) + "%"
}

func formatMillion(v float64) string {
	return formatFixed(v/1e6, 1)
}

func formatFixed(v float64, prec int) string {
	return strconv.FormatFloat(v, 'f', prec, 64)
}
