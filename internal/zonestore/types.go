package zonestore

import (
	"GeoZoneIndexService/internal/geometry"
)

type UserID string
type ZoneID string

type Zone struct {
	ID      ZoneID
	Polygon []geometry.Coord // coords in GeoJSON order: [lon,lat]
}

func (z Zone) BBox() geometry.BBox {
	return geometry.PolygonBBox(z.Polygon)
}

// SeedPoint returns a point likely inside/near polygon for BFS start.
// Strategy:
// 1) center of polygon bbox,
// 2) if not inside polygon -> first vertex.
func (z Zone) SeedPoint() geometry.Coord {
	b := z.BBox()
	c := geometry.Coord{Lon: (b.MinLon + b.MaxLon) / 2, Lat: (b.MinLat + b.MaxLat) / 2}
	if geometry.PointInPolygon(z.Polygon, c) {
		return c
	}
	if len(z.Polygon) > 0 {
		return z.Polygon[0]
	}
	return c
}
