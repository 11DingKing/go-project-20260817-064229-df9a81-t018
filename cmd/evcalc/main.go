// Command evcalc is the entry point of the European EV transition
// quantitative measurement tool. It ingests the three raw input files, cleans
// them, computes per-country indicators (resuming from checkpoints where
// possible) and writes a deterministic report.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/euroev/evcalc/internal/clean"
	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/ingest"
	"github.com/euroev/evcalc/internal/model"
	"github.com/euroev/evcalc/internal/pipeline"
	"github.com/euroev/evcalc/internal/report"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "evcalc:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("evcalc", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "path to JSON config file")
	regPath := fs.String("registrations", "", "registrations CSV path")
	empPath := fs.String("employment", "", "employment CSV path")
	invPath := fs.String("investment", "", "investment CSV path")
	startYear := fs.String("start", "", "start year (overrides config)")
	endYear := fs.String("end", "", "end year (overrides config)")
	countriesFlag := fs.String("countries", "", "comma-separated countries, or 'all'")
	outDir := fs.String("outdir", "", "output directory")
	ckptDir := fs.String("checkpoint-dir", "", "checkpoint directory")
	workers := fs.Int("workers", 0, "worker count (default from config)")
	cleanOnly := fs.Bool("clean-only", false, "only clean inputs and write cleaned CSVs")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if *regPath != "" {
		cfg.RegistrationsPath = *regPath
	}
	if *empPath != "" {
		cfg.EmploymentPath = *empPath
	}
	if *invPath != "" {
		cfg.InvestmentPath = *invPath
	}
	if *outDir != "" {
		cfg.OutputDir = *outDir
	}
	if *ckptDir != "" {
		cfg.CheckpointDir = *ckptDir
	}
	if *workers > 0 {
		cfg.Workers = *workers
	}
	if err := config.ApplyIntOverride(&cfg.StartYear, *startYear); err != nil {
		return err
	}
	if err := config.ApplyIntOverride(&cfg.EndYear, *endYear); err != nil {
		return err
	}
	if *countriesFlag != "" {
		cfg.Countries = config.ParseCountriesFlag(*countriesFlag)
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	logger := log.New(os.Stdout, "", log.LstdFlags)

	regs, regReport, regErr := ingest.ParseRegistrations(cfg.RegistrationsPath)
	emps, empReport, empErr := ingest.ParseEmployment(cfg.EmploymentPath)
	invs, invReport, invErr := ingest.ParseInvestment(cfg.InvestmentPath)
	fileReports := []ingest.FileReport{regReport, empReport, invReport}
	for _, e := range []error{regErr, empErr, invErr} {
		if e != nil {
			logger.Printf("input skip: %v", e)
		}
	}
	if regErr != nil && empErr != nil && invErr != nil {
		return fmt.Errorf("all input files failed; nothing to process")
	}

	cleanedRegs := clean.CleanRegistrations(regs, cfg)
	cleanedEmps := clean.CleanEmployment(emps, cfg)
	cleanedInvs := clean.CleanInvestment(invs, cfg)

	if *cleanOnly {
		if err := writeCleaned(cfg.OutputDir, cleanedRegs, cleanedEmps, cleanedInvs); err != nil {
			return err
		}
		logger.Printf("clean-only done: wrote cleaned CSVs to %s", filepath.Join(cfg.OutputDir, "cleaned"))
		return nil
	}

	mgr, err := pipelineNewManager(cfg.CheckpointDir)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	p := pipeline.Pipeline{
		Cfg:     cfg,
		Data:    pipeline.Dataset{Registrations: cleanedRegs, Employment: cleanedEmps, Investment: cleanedInvs},
		Mgr:     mgr,
		Workers: cfg.Workers,
		Logger:  logger,
	}
	runRes, err := p.Run(ctx)
	if err != nil {
		return err
	}

	paths, err := report.WriteReport(cfg.OutputDir, runRes.Results, fileReports, cfg)
	if err != nil {
		return err
	}
	writeRunLog(cfg.OutputDir, fileReports, runRes, paths, logger)

	logger.Printf("done: %d results (%d computed, %d loaded, %d skipped); report at %s",
		len(runRes.Results), runRes.Computed, runRes.Loaded, runRes.Skipped, cfg.OutputDir)
	return nil
}

func writeCleaned(outDir string, regs []model.Registration, emps []model.Employment, invs []model.Investment) error {
	cleanDir := filepath.Join(outDir, "cleaned")
	if err := os.MkdirAll(cleanDir, 0o755); err != nil {
		return err
	}
	type job struct {
		name    string
		header  []string
		records [][]string
	}
	jobs := []job{
		{name: "cleaned_registrations.csv", header: []string{"country", "powertrain", "year", "month", "count"}},
		{name: "cleaned_employment.csv", header: []string{"country", "sector", "year", "positions"}},
		{name: "cleaned_investment.csv", header: []string{"country", "project_type", "year", "amount_eur", "capacity_gwh"}},
	}
	for _, r := range regs {
		jobs[0].records = append(jobs[0].records, []string{
			r.Country, string(r.Powertrain), strconv.Itoa(r.Year), strconv.Itoa(r.Month),
			strconv.FormatFloat(r.Count, 'f', 0, 64),
		})
	}
	for _, e := range emps {
		jobs[1].records = append(jobs[1].records, []string{
			e.Country, e.Sector, strconv.Itoa(e.Year),
			strconv.FormatFloat(e.Positions, 'f', 0, 64),
		})
	}
	for _, iv := range invs {
		jobs[2].records = append(jobs[2].records, []string{
			iv.Country, iv.ProjectType, strconv.Itoa(iv.Year),
			strconv.FormatFloat(iv.AmountEUR, 'f', 0, 64),
			strconv.FormatFloat(iv.CapacityGWh, 'f', 2, 64),
		})
	}
	for _, j := range jobs {
		p := filepath.Join(cleanDir, j.name)
		f, err := os.Create(p)
		if err != nil {
			return fmt.Errorf("create %q: %w", p, err)
		}
		w := csv.NewWriter(f)
		writeErr := func() error {
			if err := w.Write(j.header); err != nil {
				return err
			}
			for _, rec := range j.records {
				if err := w.Write(rec); err != nil {
					return err
				}
			}
			return nil
		}()
		w.Flush()
		f.Close()
		if writeErr != nil {
			return writeErr
		}
		if err := w.Error(); err != nil {
			return err
		}
	}
	return nil
}

type runLog struct {
	Files    []ingest.FileReport `json:"files"`
	Outputs  []string            `json:"outputs"`
	Computed int                 `json:"computed"`
	Loaded   int                 `json:"loaded"`
	Skipped  int                 `json:"skipped"`
	Logs     []pipeline.LogEntry `json:"logs"`
}

func writeRunLog(outDir string, fileReports []ingest.FileReport, runRes pipeline.RunResult, paths []string, logger *log.Logger) {
	rl := runLog{
		Files: fileReports, Outputs: paths,
		Computed: runRes.Computed, Loaded: runRes.Loaded, Skipped: runRes.Skipped,
		Logs: runRes.Logs,
	}
	p := filepath.Join(outDir, "run.log.json")
	f, err := os.Create(p)
	if err != nil {
		logger.Printf("write run log: %v", err)
		return
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rl); err != nil {
		logger.Printf("encode run log: %v", err)
	}
}
