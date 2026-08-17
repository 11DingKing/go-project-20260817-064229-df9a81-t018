// Package config loads, merges and validates the runtime configuration that
// drives the cleaning window, country scope and metric weights.
package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// StressWeights control the relative contribution of each sub-indicator to the
// supply-chain stress index. They are normalised to sum to one at validation
// time so the resulting index stays in the [0, 100] range.
type StressWeights struct {
	ICEDecline    float64 `json:"ice_decline"`
	EVLag         float64 `json:"ev_lag"`
	InvestmentGap float64 `json:"investment_gap"`
}

// Config is the full, validated runtime configuration.
type Config struct {
	StartYear              int           `json:"start_year"`
	EndYear                int           `json:"end_year"`
	Countries              []string      `json:"countries"`
	OutlierFactor          float64       `json:"outlier_factor"`
	InvestmentPerJobTarget float64       `json:"investment_per_job_target"`
	StressWeights          StressWeights `json:"stress_weights"`
	RegistrationsPath      string        `json:"registrations_path"`
	EmploymentPath         string        `json:"employment_path"`
	InvestmentPath         string        `json:"investment_path"`
	OutputDir              string        `json:"output_dir"`
	CheckpointDir          string        `json:"checkpoint_dir"`
	Workers                int           `json:"workers"`
}

// Default returns a configuration with sensible defaults for the 2025-2035
// European electrification window.
func Default() Config {
	return Config{
		StartYear:              2025,
		EndYear:                2035,
		Countries:              []string{"all"},
		OutlierFactor:          5.0,
		InvestmentPerJobTarget: 300000,
		StressWeights: StressWeights{
			ICEDecline:    0.40,
			EVLag:         0.35,
			InvestmentGap: 0.25,
		},
		OutputDir:     "out",
		CheckpointDir: "checkpoint",
		Workers:       4,
	}
}

// Load reads a JSON configuration file and merges it over the defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config %q: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	return cfg, nil
}

// Validate checks invariants and normalises derived fields.
func (c *Config) Validate() error {
	if c.StartYear <= 0 || c.EndYear <= 0 {
		return fmt.Errorf("start_year and end_year must be positive")
	}
	if c.EndYear < c.StartYear {
		return fmt.Errorf("end_year (%d) must be >= start_year (%d)", c.EndYear, c.StartYear)
	}
	if c.OutlierFactor <= 0 {
		return fmt.Errorf("outlier_factor must be > 0")
	}
	if c.InvestmentPerJobTarget <= 0 {
		return fmt.Errorf("investment_per_job_target must be > 0")
	}
	if c.Workers < 1 {
		c.Workers = 1
	}
	sum := c.StressWeights.ICEDecline + c.StressWeights.EVLag + c.StressWeights.InvestmentGap
	if sum <= 0 {
		return fmt.Errorf("stress weights must sum to > 0")
	}
	c.StressWeights.ICEDecline /= sum
	c.StressWeights.EVLag /= sum
	c.StressWeights.InvestmentGap /= sum
	// Normalise the country scope: trim spaces, drop empties.
	cleaned := make([]string, 0, len(c.Countries))
	for _, cc := range c.Countries {
		cc = strings.TrimSpace(cc)
		if cc == "" {
			continue
		}
		cleaned = append(cleaned, cc)
	}
	if len(cleaned) == 0 {
		cleaned = []string{"all"}
	}
	c.Countries = cleaned
	return nil
}

// CountryScope reports whether the given canonical country is in scope.
func (c Config) CountryScope(country string) bool {
	for _, cc := range c.Countries {
		if strings.EqualFold(cc, "all") {
			return true
		}
		if strings.EqualFold(cc, country) {
			return true
		}
	}
	return false
}

// ParseCountriesFlag parses a comma-separated country list as used by the CLI.
func ParseCountriesFlag(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ApplyIntOverride replaces a config integer field from a CLI flag value.
func ApplyIntOverride(current *int, flagValue string) error {
	if flagValue == "" {
		return nil
	}
	v, err := strconv.Atoi(flagValue)
	if err != nil {
		return fmt.Errorf("invalid integer %q: %w", flagValue, err)
	}
	*current = v
	return nil
}
