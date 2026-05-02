package usecase_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"GeoZoneIndexService/internal/geometry"
	"GeoZoneIndexService/internal/index"
	"GeoZoneIndexService/internal/usecase"
	"GeoZoneIndexService/internal/zonestore"
)

const (
	ZoneTypePolygon = 2
	ZoneTypeCircle  = 1
)

func TestService_EndToEnd_CRUD_Query(t *testing.T) {
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelDebug}))

	store := zonestore.NewMemoryStore(log)
	idxMgr := index.NewIndexManager(log)
	svc := usecase.New(store, idxMgr, log)

	userID := zonestore.UserID("u1")

	// -------------------------
	// 1) POLYGON flow (type=1)
	// -------------------------
	zPoly := zonestore.Zone{
		ID: "z100",
		Polygon: []geometry.Coord{
			{Lon: 69.20, Lat: 42.30},
			{Lon: 69.25, Lat: 42.30},
			{Lon: 69.25, Lat: 42.35},
			{Lon: 69.20, Lat: 42.35},
		},
	}

	// Create polygon
	if err := svc.CreateZone(ctx, userID, zPoly, ZoneTypePolygon, 0); err != nil {
		t.Fatalf("CreateZone polygon err: %v", err)
	}

	// #1 inside
	ids, err := svc.QueryPoint(ctx, userID, 42.325, 69.225)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, []zonestore.ZoneID{"z100"})

	// #2 outside
	ids, err = svc.QueryPoint(ctx, userID, 42.325, 69.26)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, nil)

	// #3 near-edge inside
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.249999)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, []zonestore.ZoneID{"z100"})

	// #4 near-edge outside
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.250001)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, nil)

	// Update polygon: shift right
	zPoly2 := zonestore.Zone{
		ID: "z100",
		Polygon: []geometry.Coord{
			{Lon: 69.30, Lat: 42.30},
			{Lon: 69.35, Lat: 42.30},
			{Lon: 69.35, Lat: 42.35},
			{Lon: 69.30, Lat: 42.35},
		},
	}

	if err := svc.UpdateZone(ctx, userID, zPoly2, ZoneTypePolygon, 0); err != nil {
		t.Fatalf("UpdateZone polygon err: %v", err)
	}

	// old point now outside
	ids, err = svc.QueryPoint(ctx, userID, 42.325, 69.225)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, nil)

	// new point inside
	ids, err = svc.QueryPoint(ctx, userID, 42.325, 69.325)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, []zonestore.ZoneID{"z100"})

	// Delete polygon
	if err := svc.DeleteZone(ctx, userID, "z100"); err != nil {
		t.Fatalf("DeleteZone polygon err: %v", err)
	}

	ids, err = svc.QueryPoint(ctx, userID, 42.325, 69.325)
	if err != nil {
		t.Fatalf("QueryPoint err: %v", err)
	}
	expectSet(t, ids, nil)

	// -------------------------
	// 2) CIRCLE flow (type=2)
	// -------------------------
	// ВАЖНО: центр круга кладём в z.Polygon[0], радиус передаём параметром Radius.
	center := geometry.Coord{Lon: 69.23, Lat: 42.33}
	radiusMeters := 1000.0 // 1 км

	zCircle := zonestore.Zone{
		ID:      "c100",
		Polygon: []geometry.Coord{center}, // одна точка = центр
	}

	if err := svc.CreateZone(ctx, userID, zCircle, ZoneTypeCircle, radiusMeters); err != nil {
		t.Fatalf("CreateZone circle err: %v", err)
	}

	// inside near center
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.23)
	if err != nil {
		t.Fatalf("QueryPoint circle inside err: %v", err)
	}
	expectSet(t, ids, []zonestore.ZoneID{"c100"})

	// far outside (примерно +0.03 lon ~ 2-3км на этих широтах)
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.26)
	if err != nil {
		t.Fatalf("QueryPoint circle outside err: %v", err)
	}
	expectSet(t, ids, nil)

	// Update circle: move center
	newCenter := geometry.Coord{Lon: 69.30, Lat: 42.33}
	zCircle2 := zonestore.Zone{
		ID:      "c100",
		Polygon: []geometry.Coord{newCenter}, // новый центр
	}

	if err := svc.UpdateZone(ctx, userID, zCircle2, ZoneTypeCircle, radiusMeters); err != nil {
		t.Fatalf("UpdateZone circle err: %v", err)
	}

	// old center should be outside now
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.23)
	if err != nil {
		t.Fatalf("QueryPoint circle old center err: %v", err)
	}
	expectSet(t, ids, nil)

	// new center should be inside
	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.30)
	if err != nil {
		t.Fatalf("QueryPoint circle new center err: %v", err)
	}
	expectSet(t, ids, []zonestore.ZoneID{"c100"})

	// Delete circle
	if err := svc.DeleteZone(ctx, userID, "c100"); err != nil {
		t.Fatalf("DeleteZone circle err: %v", err)
	}

	ids, err = svc.QueryPoint(ctx, userID, 42.33, 69.30)
	if err != nil {
		t.Fatalf("QueryPoint after delete circle err: %v", err)
	}
	expectSet(t, ids, nil)
}

func expectSet(t *testing.T, got []zonestore.ZoneID, want []zonestore.ZoneID) {
	t.Helper()

	gm := make(map[zonestore.ZoneID]int, len(got))
	for _, id := range got {
		gm[id]++
	}
	wm := make(map[zonestore.ZoneID]int, len(want))
	for _, id := range want {
		wm[id]++
	}
	if len(gm) != len(wm) {
		t.Fatalf("unexpected set size: got=%v want=%v", got, want)
	}
	for id := range wm {
		if gm[id] != wm[id] {
			t.Fatalf("unexpected set: got=%v want=%v", got, want)
		}
	}
}
