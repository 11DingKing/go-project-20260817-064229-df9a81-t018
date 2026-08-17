// Package clean normalises raw ingested records: it unifies country and
// powertrain naming, removes duplicate observations, fills missing monthly or
// annual observations by linear interpolation, and truncates statistical
// outliers so downstream metrics are computed on a consistent, bounded series.
package clean

import (
	"math"
	"sort"
	"strings"

	"github.com/euroev/evcalc/internal/config"
	"github.com/euroev/evcalc/internal/model"
)

var countryAliases = map[string]string{
	"de":          "Germany",
	"deu":         "Germany",
	"deutschland": "Germany",
	"germany":     "Germany",
	"fr":          "France",
	"fra":         "France",
	"france":      "France",
	"it":          "Italy",
	"ita":         "Italy",
	"italy":       "Italy",
	"es":          "Spain",
	"esp":         "Spain",
	"spain":       "Spain",
	"pl":          "Poland",
	"pol":         "Poland",
	"poland":      "Poland",
	"nl":          "Netherlands",
	"nld":         "Netherlands",
	"netherlands": "Netherlands",
	"se":          "Sweden",
	"swe":         "Sweden",
	"sweden":      "Sweden",
}

var powertrainAliases = map[string]model.PowertrainType{
	"bev":              model.PowertrainBEV,
	"battery electric": model.PowertrainBEV,
	"battery_electric": model.PowertrainBEV,
	"phev":             model.PowertrainPHEV,
	"plug-in hybrid":   model.PowertrainPHEV,
	"plug_in_hybrid":   model.PowertrainPHEV,
	"hev":              model.PowertrainHEV,
	"hybrid":           model.PowertrainHEV,
	"ice":              model.PowertrainICE,
	"petrol":           model.PowertrainICE,
	"diesel":           model.PowertrainICE,
	"gasoline":         model.PowertrainICE,
	"icev":             model.PowertrainICE,
}

// NormalizeCountry maps an alias or code to the canonical country name.
// Unknown values are returned title-cased.
func NormalizeCountry(s string) string {
	s = strings.TrimSpace(s)
	if v, ok := countryAliases[strings.ToLower(s)]; ok {
		return v
	}
	return titleCase(s)
}

// NormalizePowertrain maps an alias to a canonical powertrain type. The second
// return is false if the value cannot be classified.
func NormalizePowertrain(s string) (model.PowertrainType, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if v, ok := powertrainAliases[s]; ok {
		return v, true
	}
	if v, ok := powertrainAliases[strings.ReplaceAll(s, "-", " ")]; ok {
		return v, true
	}
	if v, ok := powertrainAliases[strings.ReplaceAll(s, "_", " ")]; ok {
		return v, true
	}
	return "", false
}

func titleCase(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	parts := strings.Fields(s)
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + strings.ToLower(p[1:])
	}
	return strings.Join(parts, " ")
}

// CleanRegistrations normalises, deduplicates, outlier-truncates and fills the
// monthly registration series for the configured time window.
func CleanRegistrations(in []model.Registration, cfg config.Config) []model.Registration {
	norm := make([]model.Registration, 0, len(in))
	for _, r := range in {
		pt, ok := NormalizePowertrain(string(r.Powertrain))
		if !ok {
			continue
		}
		r.Country = NormalizeCountry(r.Country)
		r.Powertrain = pt
		if r.Count < 0 {
			r.Count = 0
		}
		norm = append(norm, r)
	}
	deduped := dedupRegistrations(norm)
	truncated := truncateRegistrations(deduped, cfg.OutlierFactor)
	filled := fillRegistrations(truncated, cfg.StartYear, cfg.EndYear)
	return filled
}

func dedupRegistrations(in []model.Registration) []model.Registration {
	type key struct {
		country string
		pt      model.PowertrainType
		year    int
		month   int
	}
	m := make(map[key]float64, len(in))
	for _, r := range in {
		k := key{r.Country, r.Powertrain, r.Year, r.Month}
		if prev, ok := m[k]; !ok || r.Count > prev {
			m[k] = r.Count
		}
	}
	out := make([]model.Registration, 0, len(m))
	for k, v := range m {
		out = append(out, model.Registration{
			Country: k.country, Powertrain: k.pt, Year: k.year, Month: k.month, Count: v,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Country != out[j].Country {
			return out[i].Country < out[j].Country
		}
		if out[i].Powertrain != out[j].Powertrain {
			return out[i].Powertrain < out[j].Powertrain
		}
		if out[i].Year != out[j].Year {
			return out[i].Year < out[j].Year
		}
		return out[i].Month < out[j].Month
	})
	return out
}

func truncateRegistrations(in []model.Registration, factor float64) []model.Registration {
	type key struct {
		country string
		pt      model.PowertrainType
	}
	groups := make(map[key][]float64)
	for _, r := range in {
		k := key{r.Country, r.Powertrain}
		groups[k] = append(groups[k], r.Count)
	}
	caps := make(map[key]float64, len(groups))
	for k, vals := range groups {
		med := median(vals)
		if med > 0 {
			caps[k] = factor * med
		} else {
			caps[k] = math.Inf(1)
		}
	}
	out := make([]model.Registration, len(in))
	for i, r := range in {
		out[i] = r
		if cap, ok := caps[key{r.Country, r.Powertrain}]; ok && r.Count > cap {
			out[i].Count = cap
		}
	}
	return out
}

func fillRegistrations(in []model.Registration, startYear, endYear int) []model.Registration {
	type key struct {
		country string
		pt      model.PowertrainType
	}
	known := make(map[key]map[int64]float64)
	for _, r := range in {
		if r.Year < startYear || r.Year > endYear {
			continue
		}
		k := key{r.Country, r.Powertrain}
		if known[k] == nil {
			known[k] = make(map[int64]float64)
		}
		known[k][monthIndex(r.Year, r.Month)] = r.Count
	}
	keys := make([]key, 0, len(known))
	for k := range known {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].country != keys[j].country {
			return keys[i].country < keys[j].country
		}
		return keys[i].pt < keys[j].pt
	})
	out := make([]model.Registration, 0)
	for _, k := range keys {
		pts := known[k]
		idxs := make([]int64, 0, len(pts))
		for idx := range pts {
			idxs = append(idxs, idx)
		}
		sort.Slice(idxs, func(i, j int) bool { return idxs[i] < idxs[j] })
		for y := startYear; y <= endYear; y++ {
			for m := 1; m <= 12; m++ {
				idx := monthIndex(y, m)
				v, ok := pts[idx]
				if !ok {
					v = interpolate(idxs, pts, idx)
				}
				out = append(out, model.Registration{
					Country: k.country, Powertrain: k.pt, Year: y, Month: m, Count: v,
				})
			}
		}
	}
	return out
}

func monthIndex(year, month int) int64 {
	return int64(year)*12 + int64(month-1)
}

func interpolate(idxs []int64, pts map[int64]float64, target int64) float64 {
	if len(idxs) == 0 {
		return 0
	}
	if target <= idxs[0] {
		return pts[idxs[0]]
	}
	if target >= idxs[len(idxs)-1] {
		return pts[idxs[len(idxs)-1]]
	}
	lo, hi := 0, len(idxs)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if idxs[mid] <= target {
			lo = mid
		} else {
			hi = mid
		}
	}
	i0, i1 := idxs[lo], idxs[hi]
	v0, v1 := pts[i0], pts[i1]
	if i1 == i0 {
		return v0
	}
	v := v0 + (v1-v0)*float64(target-i0)/float64(i1-i0)
	if v < 0 {
		v = 0
	}
	return math.Round(v)
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := append([]float64(nil), vals...)
	sort.Float64s(cp)
	n := len(cp)
	if n%2 == 1 {
		return cp[n/2]
	}
	return (cp[n/2-1] + cp[n/2]) / 2
}

// CleanEmployment normalises, deduplicates and fills the annual employment
// series for the configured time window.
func CleanEmployment(in []model.Employment, cfg config.Config) []model.Employment {
	norm := make([]model.Employment, 0, len(in))
	for _, e := range in {
		e.Country = NormalizeCountry(e.Country)
		e.Sector = strings.TrimSpace(e.Sector)
		if e.Sector == "" {
			continue
		}
		if e.Positions < 0 {
			e.Positions = 0
		}
		norm = append(norm, e)
	}
	deduped := dedupEmployment(norm)
	return fillEmployment(deduped, cfg.StartYear, cfg.EndYear)
}

func dedupEmployment(in []model.Employment) []model.Employment {
	type key struct {
		country, sector string
		year            int
	}
	m := make(map[key]float64, len(in))
	for _, e := range in {
		k := key{e.Country, e.Sector, e.Year}
		if prev, ok := m[k]; !ok || e.Positions > prev {
			m[k] = e.Positions
		}
	}
	out := make([]model.Employment, 0, len(m))
	for k, v := range m {
		out = append(out, model.Employment{Country: k.country, Sector: k.sector, Year: k.year, Positions: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Country != out[j].Country {
			return out[i].Country < out[j].Country
		}
		if out[i].Sector != out[j].Sector {
			return out[i].Sector < out[j].Sector
		}
		return out[i].Year < out[j].Year
	})
	return out
}

func fillEmployment(in []model.Employment, startYear, endYear int) []model.Employment {
	type key struct {
		country, sector string
	}
	known := make(map[key]map[int]float64)
	for _, e := range in {
		if e.Year < startYear || e.Year > endYear {
			continue
		}
		k := key{e.Country, e.Sector}
		if known[k] == nil {
			known[k] = make(map[int]float64)
		}
		known[k][e.Year] = e.Positions
	}
	keys := make([]key, 0, len(known))
	for k := range known {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].country != keys[j].country {
			return keys[i].country < keys[j].country
		}
		return keys[i].sector < keys[j].sector
	})
	out := make([]model.Employment, 0)
	for _, k := range keys {
		ypts := known[k]
		years := make([]int, 0, len(ypts))
		for y := range ypts {
			years = append(years, y)
		}
		sort.Ints(years)
		for y := startYear; y <= endYear; y++ {
			v, ok := ypts[y]
			if !ok {
				v = interpInt(years, ypts, y)
			}
			out = append(out, model.Employment{Country: k.country, Sector: k.sector, Year: y, Positions: v})
		}
	}
	return out
}

func interpInt(years []int, pts map[int]float64, target int) float64 {
	if len(years) == 0 {
		return 0
	}
	if target <= years[0] {
		return pts[years[0]]
	}
	if target >= years[len(years)-1] {
		return pts[years[len(years)-1]]
	}
	lo, hi := 0, len(years)-1
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if years[mid] <= target {
			lo = mid
		} else {
			hi = mid
		}
	}
	y0, y1 := years[lo], years[hi]
	v0, v1 := pts[y0], pts[y1]
	if y1 == y0 {
		return v0
	}
	v := v0 + (v1-v0)*float64(target-y0)/float64(y1-y0)
	if v < 0 {
		v = 0
	}
	return math.Round(v)
}

// CleanInvestment normalises and deduplicates the investment project list and
// truncates statistical outliers in the amount field.
func CleanInvestment(in []model.Investment, cfg config.Config) []model.Investment {
	norm := make([]model.Investment, 0, len(in))
	for _, inv := range in {
		inv.Country = NormalizeCountry(inv.Country)
		inv.ProjectType = strings.ToLower(strings.TrimSpace(inv.ProjectType))
		if inv.Country == "" || inv.ProjectType == "" {
			continue
		}
		if inv.AmountEUR < 0 {
			inv.AmountEUR = 0
		}
		if inv.CapacityGWh < 0 {
			inv.CapacityGWh = 0
		}
		norm = append(norm, inv)
	}
	deduped := dedupInvestment(norm)
	return truncateInvestment(deduped, cfg.OutlierFactor)
}

func dedupInvestment(in []model.Investment) []model.Investment {
	type key struct {
		country, ptype string
		year           int
		amount, cap    float64
	}
	seen := make(map[key]struct{}, len(in))
	out := make([]model.Investment, 0, len(in))
	for _, inv := range in {
		k := key{inv.Country, inv.ProjectType, inv.Year, inv.AmountEUR, inv.CapacityGWh}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, inv)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Country != out[j].Country {
			return out[i].Country < out[j].Country
		}
		if out[i].ProjectType != out[j].ProjectType {
			return out[i].ProjectType < out[j].ProjectType
		}
		if out[i].Year != out[j].Year {
			return out[i].Year < out[j].Year
		}
		return out[i].AmountEUR < out[j].AmountEUR
	})
	return out
}

func truncateInvestment(in []model.Investment, factor float64) []model.Investment {
	if len(in) == 0 {
		return in
	}
	amounts := make([]float64, 0, len(in))
	for _, inv := range in {
		amounts = append(amounts, inv.AmountEUR)
	}
	med := median(amounts)
	if med <= 0 {
		return in
	}
	cap := factor * med
	out := make([]model.Investment, len(in))
	for i, inv := range in {
		out[i] = inv
		if inv.AmountEUR > cap {
			out[i].AmountEUR = cap
		}
	}
	return out
}
