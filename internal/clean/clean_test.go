package clean

import (
	"testing"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/model"
)

func testCfg() config.Config {
	cfg := config.Default()
	cfg.StartYear = 2025
	cfg.EndYear = 2025
	return cfg
}

func TestNormalizeCountryAliases(t *testing.T) {
	cases := map[string]string{
		"DE":          "Germany",
		"Deutschland": "Germany",
		"deutschland": "Germany",
		"FR":          "France",
		"Belgium":     "Belgium",
		"":            "",
	}
	for in, want := range cases {
		if got := NormalizeCountry(in); got != want {
			t.Errorf("NormalizeCountry(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizePowertrainAliases(t *testing.T) {
	cases := map[string]model.PowertrainType{
		"battery electric": model.PowertrainBEV,
		"BATTERY_ELECTRIC": model.PowertrainBEV,
		"diesel":           model.PowertrainICE,
		"plug-in hybrid":   model.PowertrainPHEV,
		"hybrid":           model.PowertrainHEV,
	}
	for in, want := range cases {
		got, ok := NormalizePowertrain(in)
		if !ok || got != want {
			t.Errorf("NormalizePowertrain(%q) = %q,%v, want %q,true", in, got, ok, want)
		}
	}
	if _, ok := NormalizePowertrain("nuclear"); ok {
		t.Error("unknown powertrain should not normalise")
	}
}

func TestCleanRegistrationsDedupAndNormalize(t *testing.T) {
	in := []model.Registration{
		{Country: "DE", Powertrain: "battery electric", Year: 2025, Month: 1, Count: 100},
		{Country: "DE", Powertrain: "battery electric", Year: 2025, Month: 1, Count: 150}, // dup, larger wins
		{Country: "Germany", Powertrain: "BEV", Year: 2025, Month: 2, Count: 200},
	}
	out := CleanRegistrations(in, testCfg())
	// Germany, BEV, 2025 has 12 months (filled). m1 should be 150 (dup winner), m2 = 200.
	m1, m2 := findCount(out, "Germany", model.PowertrainBEV, 2025, 1), findCount(out, "Germany", model.PowertrainBEV, 2025, 2)
	if m1 != 150 {
		t.Errorf("m1 = %v, want 150 (larger duplicate)", m1)
	}
	if m2 != 200 {
		t.Errorf("m2 = %v, want 200", m2)
	}
	if len(out) != 12 {
		t.Errorf("expected 12 filled months, got %d", len(out))
	}
}

func TestCleanRegistrationsFillMonths(t *testing.T) {
	// Only Jan and Mar known; Feb should interpolate to the midpoint.
	in := []model.Registration{
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 1, Count: 100},
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 3, Count: 300},
	}
	out := CleanRegistrations(in, testCfg())
	if got := findCount(out, "X", model.PowertrainBEV, 2025, 2); got != 200 {
		t.Errorf("interpolated Feb = %v, want 200", got)
	}
	if got := findCount(out, "X", model.PowertrainBEV, 2025, 12); got != 300 {
		t.Errorf("trailing month = %v, want 300 (carry forward)", got)
	}
}

func TestCleanRegistrationsOutlierTruncation(t *testing.T) {
	// Four values, median of [100,100,100,10000] is 100, cap = 5*100 = 500.
	in := []model.Registration{
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 1, Count: 100},
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 2, Count: 100},
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 3, Count: 100},
		{Country: "X", Powertrain: "BEV", Year: 2025, Month: 4, Count: 10000},
	}
	cfg := testCfg()
	cfg.OutlierFactor = 5
	out := CleanRegistrations(in, cfg)
	if got := findCount(out, "X", model.PowertrainBEV, 2025, 4); got != 500 {
		t.Errorf("outlier truncated to %v, want 500", got)
	}
	if got := findCount(out, "X", model.PowertrainBEV, 2025, 1); got != 100 {
		t.Errorf("normal value = %v, want 100", got)
	}
}

func TestCleanEmploymentFillYears(t *testing.T) {
	cfg := config.Default()
	cfg.StartYear = 2025
	cfg.EndYear = 2027
	in := []model.Employment{
		{Country: "X", Sector: "ICE_powertrain", Year: 2025, Positions: 1000},
		{Country: "X", Sector: "ICE_powertrain", Year: 2027, Positions: 800},
	}
	out := CleanEmployment(in, cfg)
	if got := findEmp(out, "X", "ICE_powertrain", 2026); got != 900 {
		t.Errorf("interpolated 2026 = %v, want 900", got)
	}
	if got := findEmp(out, "X", "ICE_powertrain", 2025); got != 1000 {
		t.Errorf("2025 = %v, want 1000", got)
	}
}

func TestCleanInvestmentDedup(t *testing.T) {
	in := []model.Investment{
		{Country: "Germany", ProjectType: "battery", Year: 2025, AmountEUR: 1e9, CapacityGWh: 30},
		{Country: "Germany", ProjectType: "battery", Year: 2025, AmountEUR: 1e9, CapacityGWh: 30}, // exact dup
		{Country: "Germany", ProjectType: "battery", Year: 2026, AmountEUR: 2e9, CapacityGWh: 40},
	}
	out := CleanInvestment(in, testCfg())
	if len(out) != 2 {
		t.Errorf("expected 2 unique investments, got %d", len(out))
	}
}

func findCount(in []model.Registration, country string, pt model.PowertrainType, year, month int) float64 {
	for _, r := range in {
		if r.Country == country && r.Powertrain == pt && r.Year == year && r.Month == month {
			return r.Count
		}
	}
	return -1
}

func findEmp(in []model.Employment, country, sector string, year int) float64 {
	for _, e := range in {
		if e.Country == country && e.Sector == sector && e.Year == year {
			return e.Positions
		}
	}
	return -1
}
