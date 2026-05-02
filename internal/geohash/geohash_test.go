package geohash

import "testing"

func TestEncodeDecodeBBoxRoundtrip(t *testing.T) {
	lat, lon := 42.315, 69.590
	for p := 1; p <= 8; p++ {
		h := Encode(lat, lon, p)
		b, err := DecodeBBox(h)
		if err != nil {
			t.Fatalf("decode err: %v", err)
		}
		if !(lat >= b.MinLat && lat <= b.MaxLat && lon >= b.MinLon && lon <= b.MaxLon) {
			t.Fatalf("point not in bbox p=%d h=%s bbox=%+v", p, h, b)
		}
	}
}

func TestNeighborStaysSamePrecision(t *testing.T) {
	h := Encode(0, 0, 6)
	n, err := Neighbor(h, North)
	if err != nil {
		t.Fatal(err)
	}
	if len(n) != len(h) {
		t.Fatalf("precision changed: %s -> %s", h, n)
	}
}

func TestInvalidDecode(t *testing.T) {
	_, err := DecodeBBox("!!!!")
	if err == nil {
		t.Fatal("expected error")
	}
}
