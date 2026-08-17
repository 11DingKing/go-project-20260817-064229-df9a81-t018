// Package model defines the shared data structures exchanged between the
// ingest, clean, metrics, checkpoint, report and pipeline packages.
package model

// PowertrainType is the canonical classification of a vehicle powertrain.
type PowertrainType string

// Canonical powertrain categories used throughout the pipeline.
const (
	PowertrainBEV  PowertrainType = "BEV"
	PowertrainPHEV PowertrainType = "PHEV"
	PowertrainHEV  PowertrainType = "HEV"
	PowertrainICE  PowertrainType = "ICE"
)

// Registration is a monthly new-vehicle registration observation.
type Registration struct {
	Country    string         `json:"country"`
	Powertrain PowertrainType `json:"powertrain"`
	Year       int            `json:"year"`
	Month      int            `json:"month"`
	Count      float64        `json:"count"`
}

// Employment is an annual employment-position forecast for a country/sector.
type Employment struct {
	Country   string  `json:"country"`
	Sector    string  `json:"sector"`
	Year      int     `json:"year"`
	Positions float64 `json:"positions"`
}

// Investment is a single battery or parts investment project.
type Investment struct {
	Country     string  `json:"country"`
	ProjectType string  `json:"project_type"`
	Year        int     `json:"year"`
	AmountEUR   float64 `json:"amount_eur"`
	CapacityGWh float64 `json:"capacity_gwh"`
}

// YearPoint is one year of computed indicators for a country.
type YearPoint struct {
	Year               int     `json:"year"`
	TotalRegistrations float64 `json:"total_registrations"`
	BEVRegistrations   float64 `json:"bev_registrations"`
	BEVPenetration     float64 `json:"bev_penetration"`
	EmploymentICE      float64 `json:"employment_ice"`
	EmploymentEV       float64 `json:"employment_ev"`
	EmploymentTotal    float64 `json:"employment_total"`
}

// CountryResult bundles all computed indicators for a single country.
type CountryResult struct {
	Country             string      `json:"country"`
	Series              []YearPoint `json:"series"`
	BEVPenetrationStart float64     `json:"bev_penetration_start"`
	BEVPenetrationEnd   float64     `json:"bev_penetration_end"`
	CAGRBEV             float64     `json:"cagr_bev"`
	EmploymentNetChange float64     `json:"employment_net_change"`
	InvestmentTotalEUR  float64     `json:"investment_total_eur"`
	StressIndex         float64     `json:"stress_index"`
	Recomputed          bool        `json:"recomputed"`
}
