package httpapi

import (
	"GeoZoneIndexService/internal/geometry"
	"errors"
	"fmt"

	"GeoZoneIndexService/internal/zonestore"
)

type CreateZoneRequest struct {
	ZoneID  string      `json:"zone_id"` // string, потому что zonestore.ZoneID = string
	Polygon [][]float64 `json:"polygon"` // GeoJSON: [[lon,lat],...]
	Type    int         `json:"type"`
	Radius  float64     `json:"radius"`
}

type UpdateZoneRequest struct {
	Polygon [][]float64 `json:"polygon"`
	Type    int         `json:"type"`
	Radius  float64     `json:"radius"`
}

type CreateZoneResponse struct {
	ZoneID string `json:"zone_id"`
}

type ContainsResponse struct {
	Zones []string `json:"zones"`
}

func (r CreateZoneRequest) toZone() (zonestore.Zone, error) {
	if r.ZoneID == "" {
		return zonestore.Zone{}, errors.New("zone_id is required")
	}
	poly, err := parsePolygon(r.Polygon, r.Type)
	if err != nil {
		return zonestore.Zone{}, err
	}
	return zonestore.Zone{
		ID:      zonestore.ZoneID(r.ZoneID),
		Polygon: poly,
	}, nil
}

func (r UpdateZoneRequest) toPolygon() ([]geometry.Coord, error) {
	return parsePolygon(r.Polygon, r.Type)
}

func parsePolygon(raw [][]float64, Type int) ([]geometry.Coord, error) {
	if len(raw) < 3 && Type == 2 {
		return nil, errors.New("polygon must have at least 3 points")
	}
	out := make([]geometry.Coord, 0, len(raw))
	for i, p := range raw {
		if len(p) != 2 {
			return nil, fmt.Errorf("polygon point %d must be [lon,lat]", i)
		}
		out = append(out, geometry.Coord{
			Lon: p[0],
			Lat: p[1],
		})
	}
	return out, nil
}
