package report

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/ingest"
	"github.com/euroev/evcalc/internal/model"
)

func sampleResults() []model.CountryResult {
	return []model.CountryResult{
		{
			Country:             "Germany",
			BEVPenetrationStart: 0.4,
			BEVPenetrationEnd:   0.9,
			CAGRBEV:             0.28,
			EmploymentNetChange: 100000,
			InvestmentTotalEUR:  5e9,
			StressIndex:         48.5,
			Series: []model.YearPoint{
				{Year: 2025, BEVPenetration: 0.4, EmploymentTotal: 300000},
				{Year: 2026, BEVPenetration: 0.5, EmploymentTotal: 310000},
			},
		},
	}
}

func TestWriteReportFiles(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	paths, err := WriteReport(dir, sampleResults(), []ingest.FileReport{{Kind: "registrations", Accepted: 10}}, cfg)
	if err != nil {
		t.Fatalf("WriteReport: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected file %s: %v", p, err)
		}
	}
	md, _ := os.ReadFile(filepath.Join(dir, "report.md"))
	if !strings.Contains(string(md), "Germany") || !strings.Contains(string(md), "Country Comparison") {
		t.Errorf("report missing expected content:\n%s", md)
	}
	csv, _ := os.ReadFile(filepath.Join(dir, "summary.csv"))
	if !strings.Contains(string(csv), "country") || !strings.Contains(string(csv), "Germany") {
		t.Errorf("summary missing header/country:\n%s", csv)
	}
}

func TestWriteReportDeterministic(t *testing.T) {
	cfg := config.Default()
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if _, err := WriteReport(dir1, sampleResults(), nil, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteReport(dir2, sampleResults(), nil, cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report.md", "summary.csv"} {
		a, _ := os.ReadFile(filepath.Join(dir1, name))
		b, _ := os.ReadFile(filepath.Join(dir2, name))
		if string(a) != string(b) {
			t.Errorf("%s differs across runs", name)
		}
	}
}

func TestBarChart(t *testing.T) {
	out := barChart("Title", []string{"a", "b"}, []float64{1, 2}, 2, 10)
	if !strings.Contains(out, "Title") || !strings.Contains(out, "a") || !strings.Contains(out, "█") {
		t.Errorf("bar chart missing content:\n%s", out)
	}
	// Empty input is handled without panic.
	if out := barChart("Empty", nil, nil, 0, 10); !strings.Contains(out, "no data") {
		t.Errorf("empty chart:\n%s", out)
	}
}
