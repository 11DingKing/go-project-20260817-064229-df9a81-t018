package pipeline

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/euroev/evcalc/internal/checkpoint"
	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/model"
	"github.com/euroev/evcalc/internal/report"
)

func sampleDataset() Dataset {
	var regs []model.Registration
	var emps []model.Employment
	var invs []model.Investment
	for _, c := range []string{"Aland", "Bundaria", "Cymru"} {
		for y := 2025; y <= 2026; y++ {
			for m := 1; m <= 12; m++ {
				regs = append(regs, model.Registration{Country: c, Powertrain: model.PowertrainBEV, Year: y, Month: m, Count: 100})
				regs = append(regs, model.Registration{Country: c, Powertrain: model.PowertrainICE, Year: y, Month: m, Count: 100})
			}
			emps = append(emps, model.Employment{Country: c, Sector: "ICE_powertrain", Year: y, Positions: 1000})
			emps = append(emps, model.Employment{Country: c, Sector: "EV_powertrain", Year: y, Positions: 200})
		}
		invs = append(invs, model.Investment{Country: c, ProjectType: "battery", Year: 2025, AmountEUR: 1e7})
	}
	return Dataset{Registrations: regs, Employment: emps, Investment: invs}
}

func sampleCfg(workers int) config.Config {
	cfg := config.Default()
	cfg.StartYear = 2025
	cfg.EndYear = 2026
	cfg.Workers = workers
	return cfg
}

func newPipeline(t *testing.T, cfg config.Config, data Dataset, dir string) (*Pipeline, *checkpoint.Manager) {
	t.Helper()
	mgr, err := checkpoint.New(dir)
	if err != nil {
		t.Fatalf("checkpoint.New: %v", err)
	}
	return &Pipeline{Cfg: cfg, Data: data, Mgr: mgr, Workers: cfg.Workers}, mgr
}

func TestRunNormal(t *testing.T) {
	p, _ := newPipeline(t, sampleCfg(4), sampleDataset(), t.TempDir())
	res, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Results) != 3 {
		t.Fatalf("results = %d, want 3", len(res.Results))
	}
	if res.Computed != 3 || res.Loaded != 0 || res.Skipped != 0 {
		t.Fatalf("counts = computed %d loaded %d skipped %d", res.Computed, res.Loaded, res.Skipped)
	}
	// sorted by country
	if res.Results[0].Country != "Aland" || res.Results[2].Country != "Cymru" {
		t.Fatalf("order = %v", res.Results)
	}
}

func TestRunResumeFromCheckpoint(t *testing.T) {
	dir := t.TempDir()
	p, _ := newPipeline(t, sampleCfg(4), sampleDataset(), dir)
	if _, err := p.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Second run with the same checkpoint dir: everything should load.
	p2, _ := newPipeline(t, sampleCfg(4), sampleDataset(), dir)
	var computes int32
	p2.OnCompute = func(country string) { atomic.AddInt32(&computes, 1) }
	res, err := p2.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.Loaded != 3 || res.Computed != 0 {
		t.Fatalf("resume counts = loaded %d computed %d, want 3/0", res.Loaded, res.Computed)
	}
	if computes != 0 {
		t.Fatalf("OnCompute called %d times during resume, want 0", computes)
	}
}

func TestRunDeterministicConcurrent(t *testing.T) {
	data := sampleDataset()
	cfg := sampleCfg(4)

	p1, _ := newPipeline(t, cfg, data, t.TempDir())
	r1, err := p1.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p2, _ := newPipeline(t, cfg, data, t.TempDir())
	r2, err := p2.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Recomputed concurrently in separate checkpoint dirs: reports must match.
	dir1, dir2 := t.TempDir(), t.TempDir()
	if _, err := report.WriteReport(dir1, r1.Results, nil, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := report.WriteReport(dir2, r2.Results, nil, cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"report.md", "summary.csv"} {
		a, _ := os.ReadFile(filepath.Join(dir1, name))
		b, _ := os.ReadFile(filepath.Join(dir2, name))
		if string(a) != string(b) {
			t.Errorf("concurrent recompute produced different %s", name)
		}
	}
}

func TestRunCancellation(t *testing.T) {
	p, _ := newPipeline(t, sampleCfg(1), sampleDataset(), t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	p.OnCompute = func(country string) { cancel() }
	res, err := p.Run(ctx)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Results) != 1 {
		t.Fatalf("results = %d, want 1 (only first country before cancel)", len(res.Results))
	}
	if res.Results[0].Country != "Aland" {
		t.Fatalf("first country = %s, want Aland", res.Results[0].Country)
	}
	if res.Computed != 1 || res.Skipped != 2 {
		t.Fatalf("counts = computed %d skipped %d, want 1/2", res.Computed, res.Skipped)
	}
}

func TestRunFailureRecovery(t *testing.T) {
	dir := t.TempDir()
	// First run interrupted after the first country.
	p1, _ := newPipeline(t, sampleCfg(1), sampleDataset(), dir)
	ctx, cancel := context.WithCancel(context.Background())
	p1.OnCompute = func(country string) { cancel() }
	if _, err := p1.Run(ctx); err != nil {
		t.Fatal(err)
	}
	// Second run resumes and completes everything.
	p2, _ := newPipeline(t, sampleCfg(4), sampleDataset(), dir)
	res, err := p2.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 3 {
		t.Fatalf("results = %d, want 3 after recovery", len(res.Results))
	}
	if res.Loaded < 1 {
		t.Fatalf("expected at least 1 loaded checkpoint, got %d", res.Loaded)
	}
	if res.Computed+res.Loaded != 3 {
		t.Fatalf("computed+loaded = %d, want 3", res.Computed+res.Loaded)
	}
}

func TestRunEmptyDataset(t *testing.T) {
	p, _ := newPipeline(t, sampleCfg(4), Dataset{}, t.TempDir())
	res, err := p.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Results) != 0 {
		t.Fatalf("expected 0 results for empty dataset, got %d", len(res.Results))
	}
}
