package metrics

import (
	"math"
	"testing"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/model"
)

func approx(a, b float64) bool {
	return math.Abs(a-b) < 1e-6
}

func twoYearCfg() config.Config {
	cfg := config.Default()
	cfg.StartYear = 2025
	cfg.EndYear = 2026
	return cfg
}

func addMonth(regs *[]model.Registration, country string, pt model.PowertrainType, year int, count float64) {
	for m := 1; m <= 12; m++ {
		*regs = append(*regs, model.Registration{Country: country, Powertrain: pt, Year: year, Month: m, Count: count})
	}
}

func TestComputeCountryFull(t *testing.T) {
	var regs []model.Registration
	addMonth(&regs, "Atlantis", model.PowertrainBEV, 2025, 100)
	addMonth(&regs, "Atlantis", model.PowertrainBEV, 2026, 200)
	addMonth(&regs, "Atlantis", model.PowertrainICE, 2025, 900)
	addMonth(&regs, "Atlantis", model.PowertrainICE, 2026, 800)
	emps := []model.Employment{
		{Country: "Atlantis", Sector: "ICE_powertrain", Year: 2025, Positions: 1000},
		{Country: "Atlantis", Sector: "ICE_powertrain", Year: 2026, Positions: 900},
		{Country: "Atlantis", Sector: "EV_powertrain", Year: 2025, Positions: 200},
		{Country: "Atlantis", Sector: "EV_powertrain", Year: 2026, Positions: 400},
		{Country: "Atlantis", Sector: "assembly", Year: 2025, Positions: 500},
		{Country: "Atlantis", Sector: "assembly", Year: 2026, Positions: 500},
	}
	invs := []model.Investment{{Country: "Atlantis", ProjectType: "battery", Year: 2025, AmountEUR: 1e7, CapacityGWh: 10}}
	cfg := twoYearCfg()

	res := ComputeCountry("Atlantis", regs, emps, invs, cfg)
	if !approx(res.BEVPenetrationStart, 0.1) {
		t.Errorf("pen start = %v, want 0.1", res.BEVPenetrationStart)
	}
	if !approx(res.BEVPenetrationEnd, 0.2) {
		t.Errorf("pen end = %v, want 0.2", res.BEVPenetrationEnd)
	}
	if !approx(res.CAGRBEV, 1.0) {
		t.Errorf("CAGR = %v, want 1.0", res.CAGRBEV)
	}
	if !approx(res.EmploymentNetChange, 100) {
		t.Errorf("net change = %v, want 100", res.EmploymentNetChange)
	}
	if !approx(res.InvestmentTotalEUR, 1e7) {
		t.Errorf("investment = %v, want 1e7", res.InvestmentTotalEUR)
	}
	// stress = 100*(0.4*0.1 + 0.35*0.8 + 0.25*(1 - 1e7/(400*300000)))
	want := 100 * (0.4*0.1 + 0.35*0.8 + 0.25*(1-1e7/(400*300000)))
	if !approx(res.StressIndex, want) {
		t.Errorf("stress = %v, want %v", res.StressIndex, want)
	}
	if res.StressIndex < 0 || res.StressIndex > 100 {
		t.Errorf("stress %v out of [0,100]", res.StressIndex)
	}
}

func TestComputeCountryCAGREdges(t *testing.T) {
	cfg := twoYearCfg()
	// Start has no BEV (base 0) -> CAGR 0.
	var regs1 []model.Registration
	addMonth(&regs1, "A", model.PowertrainICE, 2025, 100)
	addMonth(&regs1, "A", model.PowertrainICE, 2026, 100)
	addMonth(&regs1, "A", model.PowertrainBEV, 2026, 100)
	if res := ComputeCountry("A", regs1, nil, nil, cfg); !approx(res.CAGRBEV, 0) {
		t.Errorf("CAGR with zero base = %v, want 0", res.CAGRBEV)
	}
	// End has no BEV (decays to zero) -> CAGR -1.
	var regs2 []model.Registration
	addMonth(&regs2, "B", model.PowertrainICE, 2025, 100)
	addMonth(&regs2, "B", model.PowertrainICE, 2026, 100)
	addMonth(&regs2, "B", model.PowertrainBEV, 2025, 100)
	if res := ComputeCountry("B", regs2, nil, nil, cfg); !approx(res.CAGRBEV, -1) {
		t.Errorf("CAGR decaying to zero = %v, want -1", res.CAGRBEV)
	}
}

func TestStressIndexBounds(t *testing.T) {
	cfg := twoYearCfg()
	// Max stress: ICE fully declines, no BEV, no investment.
	var maxRegs []model.Registration
	addMonth(&maxRegs, "M", model.PowertrainICE, 2025, 100)
	maxEmp := []model.Employment{
		{Country: "M", Sector: "ICE_powertrain", Year: 2025, Positions: 1000},
	}
	if res := ComputeCountry("M", maxRegs, maxEmp, nil, cfg); !approx(res.StressIndex, 100) {
		t.Errorf("max stress = %v, want 100", res.StressIndex)
	}

	// Min stress: all BEV, stable ICE jobs, investment covers EV jobs.
	var minRegs []model.Registration
	addMonth(&minRegs, "N", model.PowertrainBEV, 2025, 100)
	addMonth(&minRegs, "N", model.PowertrainBEV, 2026, 100)
	minEmp := []model.Employment{
		{Country: "N", Sector: "ICE_powertrain", Year: 2025, Positions: 1000},
		{Country: "N", Sector: "ICE_powertrain", Year: 2026, Positions: 1000},
		{Country: "N", Sector: "EV_powertrain", Year: 2026, Positions: 1000},
	}
	minInv := []model.Investment{{Country: "N", ProjectType: "battery", Year: 2025, AmountEUR: 1000 * 300000}}
	if res := ComputeCountry("N", minRegs, minEmp, minInv, cfg); !approx(res.StressIndex, 0) {
		t.Errorf("min stress = %v, want 0", res.StressIndex)
	}
}

func TestSectorClassifiers(t *testing.T) {
	ice := []string{"ICE_powertrain", "Combustion Engine", "diesel parts", "gasoline assembly"}
	for _, s := range ice {
		if !IsICESector(s) {
			t.Errorf("IsICESector(%q) = false, want true", s)
		}
	}
	ev := []string{"EV_powertrain", "battery cell", "electric motor", "ev"}
	for _, s := range ev {
		if !IsEVSector(s) {
			t.Errorf("IsEVSector(%q) = false, want true", s)
		}
	}
	neutral := []string{"assembly", "stamping", "logistics"}
	for _, s := range neutral {
		if IsICESector(s) || IsEVSector(s) {
			t.Errorf("%q should be neither ICE nor EV", s)
		}
	}
}
