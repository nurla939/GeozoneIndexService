package index

import (
	"GeoZoneIndexService/internal/geometry"
	"io"
	"log/slog"
	"testing"
)

func TestIndexAddQueryRemove(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	idx := NewGeohashIndex(log)

	square := []geometry.Coord{
		{Lon: 69.20, Lat: 42.30},
		{Lon: 69.25, Lat: 42.30},
		{Lon: 69.25, Lat: 42.35},
		{Lon: 69.20, Lat: 42.35},
	}
	seed := geometry.Coord{Lon: 69.225, Lat: 42.325}

	if err := idx.AddZone("z1", square, seed); err != nil {
		t.Fatal(err)
	}

	// inside: должно попасть либо в accepted (Full), либо в candidates (Partial)
	acc, cand := idx.QueryHashes(42.325, 69.225)
	if _, ok := acc["z1"]; !ok {
		if _, ok2 := cand["z1"]; !ok2 {
			t.Fatalf("expected z1 in accepted or candidates, got acc=%v cand=%v", keys(acc), keys(cand))
		}
	}

	// outside: индекс МОЖЕТ вернуть z1 как candidate (partial на грубых уровнях).
	// Но он не должен "принять" зону без PIP (accepted), если точка точно снаружи.
	accOut, _ := idx.QueryHashes(42.325, 69.26)
	if _, ok := accOut["z1"]; ok {
		t.Fatalf("did not expect z1 in accepted for outside point; accepted=%v", keys(accOut))
	}

	if err := idx.RemoveZone("z1"); err != nil {
		t.Fatal(err)
	}
	acc2, cand2 := idx.QueryHashes(42.325, 69.225)
	if len(acc2) != 0 || len(cand2) != 0 {
		t.Fatalf("expected empty after remove, got acc=%v cand=%v", keys(acc2), keys(cand2))
	}
}

func TestIndexNoPanicAndQueryWorks(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	idx := NewGeohashIndex(log)

	poly := []geometry.Coord{
		{Lon: 69.20, Lat: 42.30},
		{Lon: 69.25, Lat: 42.30},
		{Lon: 69.25, Lat: 42.35},
		{Lon: 69.20, Lat: 42.35},
	}
	seed := geometry.Coord{Lon: 69.225, Lat: 42.325}
	if err := idx.AddZone("z1", poly, seed); err != nil {
		t.Fatal(err)
	}

	_, _ = idx.QueryHashes(42.31, 69.21)
}

func keys(m map[ZoneID]struct{}) []ZoneID {
	out := make([]ZoneID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
