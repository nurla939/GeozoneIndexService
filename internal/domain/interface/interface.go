package _interface

import (
	"GeoZoneIndexService/internal/geometry"
	"context"

	"GeoZoneIndexService/internal/zonestore"
)

// -------------------- Usecase (Service) --------------------

// Service is the main orchestration contract: CRUD zones + query point.
type Service interface {
	CreateZone(ctx context.Context, userID zonestore.UserID, z zonestore.Zone, Type int, Radius float64) error
	UpdateZone(ctx context.Context, userID zonestore.UserID, z zonestore.Zone, Type int, Radius float64) error
	DeleteZone(ctx context.Context, userID zonestore.UserID, zoneID zonestore.ZoneID) error
	QueryPoint(ctx context.Context, userID zonestore.UserID, lat, lon float64) ([]zonestore.ZoneID, error)
}

// -------------------- Zone Store --------------------

// ZoneStore stores polygons per user (multi-tenant).
type ZoneStore interface {
	Save(ctx context.Context, userID zonestore.UserID, z zonestore.Zone) error
	Get(ctx context.Context, userID zonestore.UserID, zoneID zonestore.ZoneID) (zonestore.Zone, error)
	Delete(ctx context.Context, userID zonestore.UserID, zoneID zonestore.ZoneID) error
	List(ctx context.Context, userID zonestore.UserID) ([]zonestore.Zone, error)
}

// -------------------- Index Manager --------------------

// IndexManager returns per-user index instance.
type IndexManager interface {
	Get(userID zonestore.UserID) GeohashIndex
}

// -------------------- Geohash Index --------------------

// ZoneInHashStatus describes whether zone fully covers geohash cell.
type ZoneInHashStatus struct {
	Full bool
}

// GeohashIndex stores hash->zones and zone->hashes and supports add/remove/query.
// QueryHashes returns:
// - accepted: zones that can be immediately accepted (Full=true on any level)
// - candidates: zones that require PointInPolygon final check
// GeohashIndex — контракт индекса (то, что нужно usecase).
// Реальная реализация: *index.GeohashIndex.
type GeohashIndex interface {
	AddZone(zoneID zonestore.ZoneID, poly []geometry.Coord, seed geometry.Coord) error
	RemoveZone(zoneID zonestore.ZoneID) error
	UpdateZone(zoneID zonestore.ZoneID, poly []geometry.Coord, seed geometry.Coord) error
	QueryHashes(lat, lon float64) (accepted map[zonestore.ZoneID]struct{}, candidates map[zonestore.ZoneID]struct{})
}

// -------------------- Geometry (optional abstraction) --------------------

// CellStatus values for CellStatus() result.
type CellStatus int

const (
	Outside CellStatus = iota
	Partial
	Full
)

// Geometry provides pure geometric operations.
// Useful if you want to swap implementation later (PostGIS/S2 etc).
type Geometry interface {
	PolygonBBox(poly []geometry.Coord) geometry.BBox
	PointInPolygon(poly []geometry.Coord, p geometry.Coord) bool
	CellStatus(poly []geometry.Coord, cell geometry.BBox) CellStatus
}

// -------------------- Geohash (optional abstraction) --------------------

// GeohashBBox matches geohash.DecodeBBox return type if you wrap it.
type GeohashBBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
}

// Dir is a neighbor direction (N/S/E/W).
type Dir int

const (
	North Dir = iota
	South
	East
	West
)

// Geohash provides pure geohash operations.
// Optional abstraction if you want to swap implementation later.
type Geohash interface {
	Encode(lat, lon float64, precision int) string
	DecodeBBox(hash string) (GeohashBBox, error)
	Neighbor(hash string, dir Dir) (string, error)
}
