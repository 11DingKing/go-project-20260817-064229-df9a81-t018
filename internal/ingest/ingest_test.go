package ingest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/euroev/evcalc/internal/model"
)

func writeTempCSV(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestParseRegistrationsValid(t *testing.T) {
	body := "country,powertrain,year,month,count\n" +
		"Germany,BEV,2025,1,100\n" +
		"Germany,ICE,2025,1,200\n" +
		"France,BEV,2025,2,50\n"
	regs, report, err := ParseRegistrations(writeTempCSV(t, "r.csv", body))
	if err != nil {
		t.Fatalf("ParseRegistrations: %v", err)
	}
	if len(regs) != 3 {
		t.Fatalf("got %d records, want 3", len(regs))
	}
	if report.Accepted != 3 || report.Skipped != 0 {
		t.Fatalf("report = %+v", report)
	}
	if regs[0].Count != 100 || regs[0].Powertrain != model.PowertrainBEV {
		t.Fatalf("first record = %+v", regs[0])
	}
}

func TestParseRegistrationsSkipsBadRows(t *testing.T) {
	body := "country,powertrain,year,month,count\n" +
		"Germany,BEV,2025,1,100\n" +
		"Germany,BEV,2025,13,999\n" +
		"Germany,ICE,2025,1,notanumber\n" +
		",BEV,2025,1,10\n" +
		"Germany,BEV,2025,1,200\n"
	regs, report, err := ParseRegistrations(writeTempCSV(t, "r.csv", body))
	if err != nil {
		t.Fatalf("ParseRegistrations: %v", err)
	}
	if len(regs) != 2 {
		t.Fatalf("got %d records, want 2", len(regs))
	}
	if report.Accepted != 2 || report.Skipped != 3 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Reasons) != 3 {
		t.Fatalf("reasons = %v", report.Reasons)
	}
	if !strings.Contains(strings.Join(report.Reasons, ";"), "out of range") {
		t.Fatalf("expected out-of-range reason, got %v", report.Reasons)
	}
}

func TestParseRegistrationsMissingColumn(t *testing.T) {
	body := "country,powertrain,year,month\n" + "Germany,BEV,2025,1\n"
	_, report, err := ParseRegistrations(writeTempCSV(t, "r.csv", body))
	if err == nil {
		t.Fatal("expected error for missing count column")
	}
	if report.Empty {
		t.Fatal("file should not be flagged empty")
	}
}

func TestParseRegistrationsEmptyFile(t *testing.T) {
	// A zero-byte file has no header at all and is skipped as empty.
	_, report, err := ParseRegistrations(writeTempCSV(t, "r.csv", ""))
	if err == nil {
		t.Fatal("expected error for zero-byte file")
	}
	if !report.Empty {
		t.Fatalf("file should be flagged empty, report=%+v", report)
	}
}

func TestParseRegistrationsHeaderOnly(t *testing.T) {
	// A header with no data rows is valid and yields zero records.
	regs, report, err := ParseRegistrations(writeTempCSV(t, "r.csv", "country,powertrain,year,month,count\n"))
	if err != nil {
		t.Fatalf("header-only should not error: %v", err)
	}
	if len(regs) != 0 {
		t.Fatalf("expected 0 records, got %d", len(regs))
	}
	if report.Total != 0 {
		t.Fatalf("report.Total = %d, want 0", report.Total)
	}
}

func TestParseEmploymentAndInvestment(t *testing.T) {
	empBody := "country,sector,year,positions\n" + "Germany,ICE_powertrain,2025,120000\n"
	emps, empReport, err := ParseEmployment(writeTempCSV(t, "e.csv", empBody))
	if err != nil {
		t.Fatalf("ParseEmployment: %v", err)
	}
	if len(emps) != 1 || emps[0].Positions != 120000 {
		t.Fatalf("emps = %+v", emps)
	}
	if empReport.Accepted != 1 {
		t.Fatalf("empReport = %+v", empReport)
	}

	invBody := "country,project_type,year,amount_eur,capacity_gwh\n" +
		"Germany,battery,2025,1000000000,30\n" +
		"France,parts,2026,200000000,\n"
	invs, invReport, err := ParseInvestment(writeTempCSV(t, "i.csv", invBody))
	if err != nil {
		t.Fatalf("ParseInvestment: %v", err)
	}
	if len(invs) != 2 {
		t.Fatalf("invs = %+v", invs)
	}
	if invs[0].CapacityGWh != 30 {
		t.Fatalf("capacity = %v, want 30", invs[0].CapacityGWh)
	}
	if invs[1].CapacityGWh != 0 {
		t.Fatalf("missing capacity should default to 0, got %v", invs[1].CapacityGWh)
	}
	if invReport.Accepted != 2 {
		t.Fatalf("invReport = %+v", invReport)
	}
}
