package geometry

import "testing"

func TestPointInPolygonSquare(t *testing.T) {
	sq := []Coord{
		{Lon: 0, Lat: 0},
		{Lon: 10, Lat: 0},
		{Lon: 10, Lat: 10},
		{Lon: 0, Lat: 10},
	}
	if !PointInPolygon(sq, Coord{Lon: 5, Lat: 5}) {
		t.Fatal("expected inside")
	}
	if PointInPolygon(sq, Coord{Lon: -1, Lat: 5}) {
		t.Fatal("expected outside")
	}
}

func TestCellStatus(t *testing.T) {
	sq := []Coord{
		{Lon: 0, Lat: 0},
		{Lon: 10, Lat: 0},
		{Lon: 10, Lat: 10},
		{Lon: 0, Lat: 10},
	}
	fullCell := BBox{MinLon: 1, MinLat: 1, MaxLon: 2, MaxLat: 2}
	if CellStatus(sq, fullCell) != Full {
		t.Fatalf("expected Full")
	}
	outCell := BBox{MinLon: 20, MinLat: 20, MaxLon: 21, MaxLat: 21}
	if CellStatus(sq, outCell) != Outside {
		t.Fatalf("expected Outside")
	}
	partCell := BBox{MinLon: 9.5, MinLat: 9.5, MaxLon: 10.5, MaxLat: 10.5}
	if CellStatus(sq, partCell) != Partial {
		t.Fatalf("expected Partial")
	}
}
