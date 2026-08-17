// Package checkpoint persists per-country computation state so that an
// interrupted run can resume from the last completed country without
// recomputing already-finished work. Checkpoints are content-addressed: each
// entry stores a hash of the cleaned input slice it was derived from, so a
// change to the input invalidates the checkpoint automatically. Stored entries
// contain no wall-clock timestamps, making the on-disk state reproducible.
package checkpoint

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/euroev/evcalc/internal/model"
)

// Entry is the on-disk checkpoint representation for one country.
type Entry struct {
	Country   string              `json:"country"`
	InputHash string              `json:"input_hash"`
	Result    model.CountryResult `json:"result"`
}

// Manager reads and writes checkpoint entries in a directory.
type Manager struct {
	Dir string
}

// New creates a manager, creating the directory if necessary.
func New(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create checkpoint dir %q: %w", dir, err)
	}
	return &Manager{Dir: dir}, nil
}

func (m *Manager) path(country string) string {
	return filepath.Join(m.Dir, sanitize(country)+".json")
}

func sanitize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer(" ", "_", "/", "_", "\\", "_", ":", "_")
	return r.Replace(s)
}

// Load reads a checkpoint entry for a country. Returns (entry, true, nil) if a
// valid checkpoint exists, (zero, false, nil) if none exists.
func (m *Manager) Load(country string) (Entry, bool, error) {
	data, err := os.ReadFile(m.path(country))
	if os.IsNotExist(err) {
		return Entry{}, false, nil
	}
	if err != nil {
		return Entry{}, false, fmt.Errorf("read checkpoint %q: %w", country, err)
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, false, fmt.Errorf("parse checkpoint %q: %w", country, err)
	}
	return e, true, nil
}

// Save atomically writes a checkpoint entry (write to temp, then rename).
func (m *Manager) Save(e Entry) error {
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal checkpoint %q: %w", e.Country, err)
	}
	final := m.path(e.Country)
	tmp := final + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write checkpoint %q: %w", e.Country, err)
	}
	if err := os.Rename(tmp, final); err != nil {
		return fmt.Errorf("commit checkpoint %q: %w", e.Country, err)
	}
	return nil
}

// HashInputs computes a deterministic hash of the cleaned input scoped to a
// single country. The same input always yields the same hash.
func HashInputs(country string, regs []model.Registration, emp []model.Employment, inv []model.Investment) string {
	fregs := filterRegs(country, regs)
	femp := filterEmp(country, emp)
	finv := filterInv(country, inv)
	sort.Slice(fregs, regLess(fregs))
	sort.Slice(femp, empLess(femp))
	sort.Slice(finv, invLess(finv))

	h := fnv.New64a()
	enc := json.NewEncoder(h)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(country)
	_ = enc.Encode(fregs)
	_ = enc.Encode(femp)
	_ = enc.Encode(finv)
	return fmt.Sprintf("%016x", h.Sum64())
}

func filterRegs(country string, in []model.Registration) []model.Registration {
	out := make([]model.Registration, 0, len(in))
	for _, r := range in {
		if r.Country == country {
			out = append(out, r)
		}
	}
	return out
}

func filterEmp(country string, in []model.Employment) []model.Employment {
	out := make([]model.Employment, 0, len(in))
	for _, e := range in {
		if e.Country == country {
			out = append(out, e)
		}
	}
	return out
}

func filterInv(country string, in []model.Investment) []model.Investment {
	out := make([]model.Investment, 0, len(in))
	for _, iv := range in {
		if iv.Country == country {
			out = append(out, iv)
		}
	}
	return out
}

func regLess(s []model.Registration) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := s[i], s[j]
		if a.Country != b.Country {
			return a.Country < b.Country
		}
		if a.Powertrain != b.Powertrain {
			return a.Powertrain < b.Powertrain
		}
		if a.Year != b.Year {
			return a.Year < b.Year
		}
		return a.Month < b.Month
	}
}

func empLess(s []model.Employment) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := s[i], s[j]
		if a.Country != b.Country {
			return a.Country < b.Country
		}
		if a.Sector != b.Sector {
			return a.Sector < b.Sector
		}
		return a.Year < b.Year
	}
}

func invLess(s []model.Investment) func(i, j int) bool {
	return func(i, j int) bool {
		a, b := s[i], s[j]
		if a.Country != b.Country {
			return a.Country < b.Country
		}
		if a.ProjectType != b.ProjectType {
			return a.ProjectType < b.ProjectType
		}
		if a.Year != b.Year {
			return a.Year < b.Year
		}
		return a.AmountEUR < b.AmountEUR
	}
}
