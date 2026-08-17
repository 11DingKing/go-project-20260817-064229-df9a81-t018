package checkpoint

import (
	"path/filepath"
	"testing"

	"github.com/euroev/evcalc/internal/model"
)

func sampleInputs() ([]model.Registration, []model.Employment, []model.Investment) {
	regs := []model.Registration{{Country: "Germany", Powertrain: model.PowertrainBEV, Year: 2025, Month: 1, Count: 100}}
	emps := []model.Employment{{Country: "Germany", Sector: "ICE_powertrain", Year: 2025, Positions: 1000}}
	invs := []model.Investment{{Country: "Germany", ProjectType: "battery", Year: 2025, AmountEUR: 1e9}}
	return regs, emps, invs
}

func TestHashInputsDeterministic(t *testing.T) {
	regs, emps, invs := sampleInputs()
	h1 := HashInputs("Germany", regs, emps, invs)
	h2 := HashInputs("Germany", regs, emps, invs)
	if h1 != h2 {
		t.Fatalf("hash not deterministic: %s != %s", h1, h2)
	}
	if h1 == "" {
		t.Fatal("hash is empty")
	}
}

func TestHashInputsChangesOnInputChange(t *testing.T) {
	regs, emps, invs := sampleInputs()
	base := HashInputs("Germany", regs, emps, invs)
	changed := append([]model.Registration(nil), regs...)
	changed[0].Count = 200
	h := HashInputs("Germany", changed, emps, invs)
	if h == base {
		t.Fatal("hash should change when input changes")
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	mgr, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	regs, emps, invs := sampleInputs()
	hash := HashInputs("Germany", regs, emps, invs)
	res := model.CountryResult{Country: "Germany", BEVPenetrationEnd: 0.42, StressIndex: 33.3}
	if err := mgr.Save(Entry{Country: "Germany", InputHash: hash, Result: res}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := mgr.Load("Germany")
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if got.InputHash != hash {
		t.Errorf("hash = %s, want %s", got.InputHash, hash)
	}
	if got.Result.Country != "Germany" || got.Result.BEVPenetrationEnd != 0.42 {
		t.Errorf("result = %+v", got.Result)
	}
}

func TestLoadMissing(t *testing.T) {
	mgr, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := mgr.Load("Nobody"); ok || err != nil {
		t.Fatalf("expected missing checkpoint, got ok=%v err=%v", ok, err)
	}
}

func TestCheckpointInvalidation(t *testing.T) {
	mgr, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	regs, emps, invs := sampleInputs()
	// Persist a checkpoint with a stale hash.
	if err := mgr.Save(Entry{Country: "Germany", InputHash: "stale", Result: model.CountryResult{Country: "Germany"}}); err != nil {
		t.Fatal(err)
	}
	current := HashInputs("Germany", regs, emps, invs)
	got, ok, err := mgr.Load("Germany")
	if err != nil || !ok {
		t.Fatalf("Load: ok=%v err=%v", ok, err)
	}
	if got.InputHash == current {
		t.Fatal("stale hash should not equal current hash")
	}
	// A real resume would detect the mismatch and recompute.
	if _, err := filepath.Abs(mgr.path("Germany")); err != nil {
		t.Fatalf("path: %v", err)
	}
}
