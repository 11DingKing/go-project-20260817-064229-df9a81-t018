// Package pipeline orchestrates the per-country computation: it partitions the
// cleaned datasets by country, resumes from existing checkpoints where the
// input is unchanged, computes missing results concurrently with a bounded
// worker pool, and respects context cancellation so an interrupted run leaves
// a consistent, resumable state. Returned results and logs are sorted so a run
// is reproducible regardless of scheduling.
package pipeline

import (
	"context"
	"log"
	"sort"
	"sync"

	"github.com/euroev/evcalc/internal/checkpoint"
	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/metrics"
	"github.com/euroev/evcalc/internal/model"
)

// Dataset holds the cleaned inputs shared across all countries.
type Dataset struct {
	Registrations []model.Registration
	Employment    []model.Employment
	Investment    []model.Investment
}

// LogEntry is a human-readable note produced during the run.
type LogEntry struct {
	Country string `json:"country"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// RunResult is the outcome of a pipeline run.
type RunResult struct {
	Results  []model.CountryResult
	Logs     []LogEntry
	Computed int
	Loaded   int
	Skipped  int
}

// Pipeline drives per-country computation.
type Pipeline struct {
	Cfg     config.Config
	Data    Dataset
	Mgr     *checkpoint.Manager
	Workers int
	Logger  *log.Logger
	// OnCompute is invoked after a country is determined to need recomputation
	// (before the computation). It is intended for tests and observability.
	OnCompute func(country string)
}

// Run executes the pipeline for every in-scope country. Already-completed
// countries whose input hash matches their checkpoint are loaded; the rest are
// computed concurrently. Context cancellation stops dispatching new countries;
// already-running countries finish and are persisted so a later Run resumes.
func (p *Pipeline) Run(ctx context.Context) (RunResult, error) {
	workers := p.Workers
	if workers < 1 {
		workers = 1
	}
	countries := p.countries()
	if len(countries) == 0 {
		return RunResult{}, nil
	}

	results := make([]model.CountryResult, len(countries))
	loaded := make([]bool, len(countries))
	computed := make([]bool, len(countries))
	var logs []LogEntry
	var logsMu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)

dispatch:
	for i, country := range countries {
		if err := ctx.Err(); err != nil {
			p.logf(&logs, &logsMu, country, "skip", "cancelled before dispatch: "+err.Error())
			break dispatch
		}
		select {
		case sem <- struct{}{}:
			if err := ctx.Err(); err != nil {
				<-sem
				p.logf(&logs, &logsMu, country, "skip", "cancelled after acquiring worker: "+err.Error())
				break dispatch
			}
		case <-ctx.Done():
			p.logf(&logs, &logsMu, country, "skip", "cancelled while waiting for worker: "+ctx.Err().Error())
			break dispatch
		}
		wg.Add(1)
		go func(idx int, c string) {
			defer wg.Done()
			defer func() { <-sem }()
			res, fromCheckpoint, err := p.processCountry(ctx, c)
			if err != nil {
				p.logf(&logs, &logsMu, c, "error", err.Error())
				return
			}
			results[idx] = res
			if fromCheckpoint {
				loaded[idx] = true
			} else {
				computed[idx] = true
			}
		}(i, country)
	}
	wg.Wait()

	out := RunResult{}
	for i := range countries {
		switch {
		case loaded[i]:
			out.Results = append(out.Results, results[i])
			out.Loaded++
		case computed[i]:
			out.Results = append(out.Results, results[i])
			out.Computed++
		default:
			out.Skipped++
		}
	}
	out.Logs = logs
	sort.Slice(out.Results, func(i, j int) bool { return out.Results[i].Country < out.Results[j].Country })
	sort.Slice(out.Logs, func(i, j int) bool {
		if out.Logs[i].Country != out.Logs[j].Country {
			return out.Logs[i].Country < out.Logs[j].Country
		}
		return out.Logs[i].Message < out.Logs[j].Message
	})
	return out, nil
}

func (p *Pipeline) processCountry(ctx context.Context, country string) (model.CountryResult, bool, error) {
	hash := checkpoint.HashInputs(country, p.Data.Registrations, p.Data.Employment, p.Data.Investment)
	entry, ok, err := p.Mgr.Load(country)
	if err != nil {
		return model.CountryResult{}, false, err
	}
	if ok && entry.InputHash == hash {
		entry.Result.Recomputed = false
		return entry.Result, true, nil
	}
	if err := ctx.Err(); err != nil {
		return model.CountryResult{}, false, err
	}
	if p.OnCompute != nil {
		p.OnCompute(country)
	}
	res := metrics.ComputeCountry(country, p.Data.Registrations, p.Data.Employment, p.Data.Investment, p.Cfg)
	res.Recomputed = true
	if err := p.Mgr.Save(checkpoint.Entry{Country: country, InputHash: hash, Result: res}); err != nil {
		// A failed checkpoint write is non-fatal: the result is still usable,
		// a later run will simply recompute this country.
		return res, false, nil
	}
	return res, false, nil
}

func (p *Pipeline) countries() []string {
	set := make(map[string]struct{})
	for _, r := range p.Data.Registrations {
		set[r.Country] = struct{}{}
	}
	for _, e := range p.Data.Employment {
		set[e.Country] = struct{}{}
	}
	for _, iv := range p.Data.Investment {
		set[iv.Country] = struct{}{}
	}
	out := make([]string, 0, len(set))
	for c := range set {
		if p.Cfg.CountryScope(c) {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	return out
}

func (p *Pipeline) logf(logs *[]LogEntry, mu *sync.Mutex, country, level, msg string) {
	mu.Lock()
	*logs = append(*logs, LogEntry{Country: country, Level: level, Message: msg})
	mu.Unlock()
	if p.Logger != nil {
		p.Logger.Printf("[%s] %s: %s", level, country, msg)
	}
}
