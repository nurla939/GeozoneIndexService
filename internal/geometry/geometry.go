package geometry

import "math"

type Coord struct {
	Lon float64
	Lat float64
}

type BBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
}

func (b BBox) Intersects(o BBox) bool {
	if b.MaxLon < o.MinLon || b.MinLon > o.MaxLon {
		return false
	}
	if b.MaxLat < o.MinLat || b.MinLat > o.MaxLat {
		return false
	}
	return true
}

func (b BBox) ContainsPoint(lat, lon float64) bool {
	return lat >= b.MinLat && lat <= b.MaxLat && lon >= b.MinLon && lon <= b.MaxLon
}

func PolygonBBox(poly []Coord) BBox {
	if len(poly) == 0 {
		return BBox{}
	}
	minLat, maxLat := poly[0].Lat, poly[0].Lat
	minLon, maxLon := poly[0].Lon, poly[0].Lon
	for i := 1; i < len(poly); i++ {
		if poly[i].Lat < minLat {
			minLat = poly[i].Lat
		}
		if poly[i].Lat > maxLat {
			maxLat = poly[i].Lat
		}
		if poly[i].Lon < minLon {
			minLon = poly[i].Lon
		}
		if poly[i].Lon > maxLon {
			maxLon = poly[i].Lon
		}
	}
	return BBox{MinLat: minLat, MaxLat: maxLat, MinLon: minLon, MaxLon: maxLon}
}

// Ray casting. Assumes polygon ring; if not closed, we treat last->first as edge.
func PointInPolygon(poly []Coord, p Coord) bool {
	n := len(poly)
	if n < 3 {
		return false
	}
	inside := false
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := poly[i].Lon, poly[i].Lat
		xj, yj := poly[j].Lon, poly[j].Lat
		intersect := ((yi > p.Lat) != (yj > p.Lat)) &&
			(p.Lon < (xj-xi)*(p.Lat-yi)/(yj-yi+0.0)+xi)
		if intersect {
			inside = !inside
		}
		j = i
	}
	return inside
}

type CellCoverStatus int

const (
	Outside CellCoverStatus = iota
	Partial
	Full
)

func CellStatus(poly []Coord, cell BBox) CellCoverStatus {
	if len(poly) < 3 {
		return Outside
	}

	// Quick reject by polygon bbox intersection
	pb := PolygonBBox(poly)
	if !pb.Intersects(cell) {
		return Outside
	}

	// corners
	corners := []Coord{
		{Lon: cell.MinLon, Lat: cell.MinLat},
		{Lon: cell.MinLon, Lat: cell.MaxLat},
		{Lon: cell.MaxLon, Lat: cell.MinLat},
		{Lon: cell.MaxLon, Lat: cell.MaxLat},
	}

	inCount := 0
	for _, c := range corners {
		if PointInPolygon(poly, c) {
			inCount++
		}
	}

	// If all corners inside, it may still cross boundary for concave polygons.
	// We ensure bbox edges do NOT intersect polygon edges -> then Full.
	anyEdgeIntersect := bboxIntersectsPolygon(cell, poly)

	switch {
	case inCount == 4 && !anyEdgeIntersect:
		return Full
	case inCount == 0 && !anyEdgeIntersect:
		// Also need to handle polygon completely inside cell -> then Partial (cell not inside polygon)
		// Check if any polygon vertex lies inside cell -> Partial
		for _, v := range poly {
			if cell.ContainsPoint(v.Lat, v.Lon) {
				return Partial
			}
		}
		return Outside
	default:
		return Partial
	}
}

func bboxIntersectsPolygon(b BBox, poly []Coord) bool {
	// bbox edges as segments
	bEdges := [][2]Coord{
		{{Lon: b.MinLon, Lat: b.MinLat}, {Lon: b.MaxLon, Lat: b.MinLat}},
		{{Lon: b.MaxLon, Lat: b.MinLat}, {Lon: b.MaxLon, Lat: b.MaxLat}},
		{{Lon: b.MaxLon, Lat: b.MaxLat}, {Lon: b.MinLon, Lat: b.MaxLat}},
		{{Lon: b.MinLon, Lat: b.MaxLat}, {Lon: b.MinLon, Lat: b.MinLat}},
	}
	n := len(poly)
	for i := 0; i < n; i++ {
		a := poly[i]
		c := poly[(i+1)%n]
		for _, e := range bEdges {
			if segmentsIntersect(e[0], e[1], a, c) {
				return true
			}
		}
	}
	return false
}

func segmentsIntersect(p1, p2, q1, q2 Coord) bool {
	// General segment intersection with orientation + bounding checks
	o1 := orient(p1, p2, q1)
	o2 := orient(p1, p2, q2)
	o3 := orient(q1, q2, p1)
	o4 := orient(q1, q2, p2)

	if o1*o2 < 0 && o3*o4 < 0 {
		return true
	}

	// collinear cases
	if o1 == 0 && onSegment(p1, p2, q1) {
		return true
	}
	if o2 == 0 && onSegment(p1, p2, q2) {
		return true
	}
	if o3 == 0 && onSegment(q1, q2, p1) {
		return true
	}
	if o4 == 0 && onSegment(q1, q2, p2) {
		return true
	}

	return false
}

func orient(a, b, c Coord) float64 {
	// cross product (b-a) x (c-a)
	v := (b.Lon-a.Lon)*(c.Lat-a.Lat) - (b.Lat-a.Lat)*(c.Lon-a.Lon)
	if math.Abs(v) < 1e-12 {
		return 0
	}
	if v > 0 {
		return 1
	}
	return -1
}

func onSegment(a, b, p Coord) bool {
	return p.Lon >= math.Min(a.Lon, b.Lon)-1e-12 &&
		p.Lon <= math.Max(a.Lon, b.Lon)+1e-12 &&
		p.Lat >= math.Min(a.Lat, b.Lat)-1e-12 &&
		p.Lat <= math.Max(a.Lat, b.Lat)+1e-12
}
func CircleToPolygon(center Coord, radiusMeters float64, segments int) []Coord {
	if segments < 8 {
		segments = 8 // минимальная защита
	}

	// Перевод радиуса в градусы
	// 1 градус широты ≈ 111320 м
	dLat := radiusMeters / 111320.0

	// 1 градус долготы зависит от широты
	latRad := center.Lat * math.Pi / 180.0
	dLon := radiusMeters / (111320.0 * math.Cos(latRad))

	polygon := make([]Coord, 0, segments+1)

	for i := 0; i < segments; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(segments)

		lat := center.Lat + dLat*math.Sin(theta)
		lon := center.Lon + dLon*math.Cos(theta)

		polygon = append(polygon, Coord{
			Lon: lon,
			Lat: lat,
		})
	}

	// Замыкаем полигон
	polygon = append(polygon, polygon[0])

	return polygon
}
