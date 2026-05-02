package zonestore

import (
	"GeoZoneIndexService/internal/geometry"
	"context"
	"io"
	"log/slog"
	"testing"
)

func TestMemoryStoreCRUD(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	s := NewMemoryStore(log)
	ctx := context.Background()

	u := UserID("u1")
	z := Zone{
		ID: "z1",
		Polygon: []geometry.Coord{
			{Lon: 0, Lat: 0},
			{Lon: 10, Lat: 0},
			{Lon: 10, Lat: 10},
			{Lon: 0, Lat: 10},
		},
	}

	// Save
	if err := s.Save(ctx, u, z); err != nil {
		t.Fatal(err)
	}

	// Get
	got, err := s.Get(ctx, u, z.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != z.ID {
		t.Fatalf("bad get ID: got=%v want=%v", got.ID, z.ID)
	}
	if len(got.Polygon) != len(z.Polygon) {
		t.Fatalf("bad get polygon len: got=%d want=%d", len(got.Polygon), len(z.Polygon))
	}

	// List
	list, err := s.List(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != z.ID {
		t.Fatalf("bad list: %+v", list)
	}

	// Delete
	if err := s.Delete(ctx, u, z.ID); err != nil {
		t.Fatal(err)
	}

	// Get after delete -> ErrNotFound
	if _, err := s.Get(ctx, u, z.ID); err == nil {
		t.Fatal("expected not found")
	} else if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}

	// List after delete -> empty (or nil)
	list, err = s.List(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("expected empty list, got: %+v", list)
	}

	// Delete again -> ErrNotFound
	if err := s.Delete(ctx, u, z.ID); err == nil {
		t.Fatal("expected not found on second delete")
	} else if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}
}
