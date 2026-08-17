// Package metrics computes the headline indicators for a single country from
// cleaned datasets: BEV penetration, CAGR, net employment change and the
// supply-chain stress index, together with the per-year series used by the
// report. All sums are evaluated over a fixed, sorted powertrain order so the
// floating-point result is identical for identical input regardless of map
// iteration order.
package metrics

import (
	"math"
	"sort"
	"strings"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/model"
)

// IsICESector reports whether a sector name describes an ICE-related workforce.
func IsICESector(sector string) bool {
	s := strings.ToLower(strings.TrimSpace(sector))
	for _, k := range []string{"ice", "combust", "petrol", "diesel", "gasoline"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// IsEVSector reports whether a sector name describes an EV-related workforce.
func IsEVSector(sector string) bool {
	s := strings.ToLower(strings.TrimSpace(sector))
	if s == "ev" {
		return true
	}
	for _, k := range []string{"battery", "electric", "ev_"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// ComputeCountry derives all indicators for a single country from the cleaned,
// shared datasets restricted to the configured time window.
func ComputeCountry(country string, regs []model.Registration, emp []model.Employment, inv []model.Investment, cfg config.Config) model.CountryResult {
	res := model.CountryResult{Country: country}

	type pkey struct {
		pt model.PowertrainType
		y  int
	}
	yearly := make(map[pkey]float64)
	ptSet := make(map[model.PowertrainType]struct{})
	for _, r := range regs {
		if r.Country != country {
			continue
		}
		if r.Year < cfg.StartYear || r.Year > cfg.EndYear {
			continue
		}
		yearly[pkey{r.Powertrain, r.Year}] += r.Count
		ptSet[r.Powertrain] = struct{}{}
	}
	ptsOrder := make([]model.PowertrainType, 0, len(ptSet))
	for pt := range ptSet {
		ptsOrder = append(ptsOrder, pt)
	}
	sort.Slice(ptsOrder, func(i, j int) bool { return ptsOrder[i] < ptsOrder[j] })

	years := make([]int, 0, cfg.EndYear-cfg.StartYear+1)
	for y := cfg.StartYear; y <= cfg.EndYear; y++ {
		years = append(years, y)
	}

	res.Series = make([]model.YearPoint, 0, len(years))
	for _, y := range years {
		var total float64
		for _, pt := range ptsOrder {
			total += yearly[pkey{pt, y}]
		}
		bev := yearly[pkey{model.PowertrainBEV, y}]
		pen := 0.0
		if total > 0 {
			pen = bev / total
		}
		var eICE, eEV, eTot float64
		for _, e := range emp {
			if e.Country != country || e.Year != y {
				continue
			}
			eTot += e.Positions
			if IsICESector(e.Sector) {
				eICE += e.Positions
			}
			if IsEVSector(e.Sector) {
				eEV += e.Positions
			}
		}
		res.Series = append(res.Series, model.YearPoint{
			Year:               y,
			TotalRegistrations: total,
			BEVRegistrations:   bev,
			BEVPenetration:     pen,
			EmploymentICE:      eICE,
			EmploymentEV:       eEV,
			EmploymentTotal:    eTot,
		})
	}

	res.BEVPenetrationStart = pointAt(res.Series, cfg.StartYear).BEVPenetration
	res.BEVPenetrationEnd = pointAt(res.Series, cfg.EndYear).BEVPenetration

	bevStart := pointAt(res.Series, cfg.StartYear).BEVRegistrations
	bevEnd := pointAt(res.Series, cfg.EndYear).BEVRegistrations
	res.CAGRBEV = cagr(bevStart, bevEnd, cfg.EndYear-cfg.StartYear)

	empStart := pointAt(res.Series, cfg.StartYear).EmploymentTotal
	empEnd := pointAt(res.Series, cfg.EndYear).EmploymentTotal
	res.EmploymentNetChange = empEnd - empStart

	for _, iv := range inv {
		if iv.Country != country {
			continue
		}
		if iv.Year < cfg.StartYear || iv.Year > cfg.EndYear {
			continue
		}
		res.InvestmentTotalEUR += iv.AmountEUR
	}

	res.StressIndex = stressIndex(res.Series, res.InvestmentTotalEUR, cfg)
	return res
}

func pointAt(series []model.YearPoint, year int) model.YearPoint {
	for _, p := range series {
		if p.Year == year {
			return p
		}
	}
	return model.YearPoint{}
}

// cagr computes the compound annual growth rate of a series from start to end
// over the given number of years. A non-positive base is reported as 0 because
// no finite rate is meaningful; a positive base decaying to zero is -1.
func cagr(start, end float64, years int) float64 {
	if years <= 0 {
		return 0
	}
	if start <= 0 {
		return 0
	}
	if end <= 0 {
		return -1
	}
	return math.Pow(end/start, 1.0/float64(years)) - 1
}

// stressIndex combines three normalised sub-indicators into a [0, 100] score:
// ICE employment decline pressure, EV transition lag (1 - BEV penetration at
// end) and the investment gap (1 - investment coverage of EV jobs).
func stressIndex(series []model.YearPoint, investmentTotal float64, cfg config.Config) float64 {
	start := pointAt(series, cfg.StartYear)
	end := pointAt(series, cfg.EndYear)

	var iceDeclinePressure float64
	if start.EmploymentICE > 0 {
		iceDeclinePressure = (start.EmploymentICE - end.EmploymentICE) / start.EmploymentICE
	}
	iceDeclinePressure = clamp01(iceDeclinePressure)

	pen := clamp01(end.BEVPenetration)
	evLag := 1 - pen

	need := end.EmploymentEV * cfg.InvestmentPerJobTarget
	coverage := 0.0
	if need > 0 {
		coverage = investmentTotal / need
	}
	coverage = clamp01(coverage)
	investmentGap := 1 - coverage

	w := cfg.StressWeights
	score := 100 * (w.ICEDecline*iceDeclinePressure + w.EVLag*evLag + w.InvestmentGap*investmentGap)
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
