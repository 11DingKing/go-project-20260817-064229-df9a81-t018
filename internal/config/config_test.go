package config

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefault(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.StartYear != 2025 || cfg.EndYear != 2035 {
		t.Fatalf("default window = %d-%d, want 2025-2035", cfg.StartYear, cfg.EndYear)
	}
	if cfg.Workers != 4 {
		t.Fatalf("default workers = %d, want 4", cfg.Workers)
	}
	if cfg.OutlierFactor != 5.0 {
		t.Fatalf("default outlier factor = %v, want 5", cfg.OutlierFactor)
	}
	if len(cfg.Countries) != 1 || cfg.Countries[0] != "all" {
		t.Fatalf("default countries = %v, want [all]", cfg.Countries)
	}
}

func TestLoadFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	body := `{"start_year":2020,"end_year":2028,"countries":["Germany","France"],"workers":2}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.StartYear != 2020 || cfg.EndYear != 2028 {
		t.Fatalf("window = %d-%d, want 2020-2028", cfg.StartYear, cfg.EndYear)
	}
	if cfg.Workers != 2 {
		t.Fatalf("workers = %d, want 2", cfg.Workers)
	}
	if len(cfg.Countries) != 2 || cfg.Countries[0] != "Germany" {
		t.Fatalf("countries = %v", cfg.Countries)
	}
}

func TestValidateNormalisesWeights(t *testing.T) {
	cfg := Default()
	cfg.StressWeights = StressWeights{ICEDecline: 1, EVLag: 2, InvestmentGap: 3}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	sum := cfg.StressWeights.ICEDecline + cfg.StressWeights.EVLag + cfg.StressWeights.InvestmentGap
	if math.Abs(sum-1.0) > 1e-9 {
		t.Fatalf("weights sum = %v, want 1", sum)
	}
	if math.Abs(cfg.StressWeights.ICEDecline-1.0/6.0) > 1e-9 {
		t.Fatalf("ICE weight = %v, want 1/6", cfg.StressWeights.ICEDecline)
	}
}

func TestValidateErrors(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Config)
	}{
		{"end before start", func(c *Config) { c.EndYear = c.StartYear - 1 }},
		{"zero outlier factor", func(c *Config) { c.OutlierFactor = 0 }},
		{"zero per job target", func(c *Config) { c.InvestmentPerJobTarget = 0 }},
		{"zero weights", func(c *Config) { c.StressWeights = StressWeights{} }},
		{"non-positive start", func(c *Config) { c.StartYear = 0 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mut(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("expected error, got nil")
			}
		})
	}
}

func TestCountryScope(t *testing.T) {
	cfg := Default()
	cfg.Countries = []string{"Germany", "France"}
	if !cfg.CountryScope("Germany") || !cfg.CountryScope("France") {
		t.Fatal("expected Germany and France in scope")
	}
	if cfg.CountryScope("Italy") {
		t.Fatal("Italy should be out of scope")
	}
	cfg.Countries = []string{"all"}
	if !cfg.CountryScope("Anything") {
		t.Fatal("all scope should include everything")
	}
}

func TestParseCountriesFlag(t *testing.T) {
	got := ParseCountriesFlag(" a , B ,c")
	want := []string{"a", "B", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if ParseCountriesFlag("") != nil {
		t.Fatal("empty flag should yield nil")
	}
}
