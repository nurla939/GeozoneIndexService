package geohash

import (
	"errors"
	"math"
	"strings"
)

const base32Alphabet = "0123456789bcdefghjkmnpqrstuvwxyz"

var base32Index [128]int

func init() {
	for i := range base32Index {
		base32Index[i] = -1
	}
	for i := 0; i < len(base32Alphabet); i++ {
		base32Index[base32Alphabet[i]] = i
	}
}

type BBox struct {
	MinLat float64
	MinLon float64
	MaxLat float64
	MaxLon float64
}

func (b BBox) Center() (lat, lon float64) {
	return (b.MinLat + b.MaxLat) / 2, (b.MinLon + b.MaxLon) / 2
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

func Encode(lat, lon float64, precision int) string {
	if precision <= 0 {
		return ""
	}
	latMin, latMax := -90.0, 90.0
	lonMin, lonMax := -180.0, 180.0

	var out strings.Builder
	out.Grow(precision)

	bit := 0
	ch := 0
	even := true

	for out.Len() < precision {
		if even {
			mid := (lonMin + lonMax) / 2
			if lon >= mid {
				ch = (ch << 1) | 1
				lonMin = mid
			} else {
				ch = (ch << 1)
				lonMax = mid
			}
		} else {
			mid := (latMin + latMax) / 2
			if lat >= mid {
				ch = (ch << 1) | 1
				latMin = mid
			} else {
				ch = (ch << 1)
				latMax = mid
			}
		}
		even = !even
		bit++
		if bit == 5 {
			out.WriteByte(base32Alphabet[ch])
			bit = 0
			ch = 0
		}
	}
	return out.String()
}

func DecodeBBox(hash string) (BBox, error) {
	if hash == "" {
		return BBox{}, errors.New("empty geohash")
	}

	latMin, latMax := -90.0, 90.0
	lonMin, lonMax := -180.0, 180.0
	even := true

	for i := 0; i < len(hash); i++ {
		c := hash[i]
		v := -1
		if int(c) < len(base32Index) {
			v = base32Index[c]
		}
		if v < 0 {
			return BBox{}, errors.New("invalid geohash char")
		}

		for mask := 16; mask != 0; mask >>= 1 {
			bit := (v & mask) != 0
			if even {
				mid := (lonMin + lonMax) / 2
				if bit {
					lonMin = mid
				} else {
					lonMax = mid
				}
			} else {
				mid := (latMin + latMax) / 2
				if bit {
					latMin = mid
				} else {
					latMax = mid
				}
			}
			even = !even
		}
	}

	return BBox{MinLat: latMin, MaxLat: latMax, MinLon: lonMin, MaxLon: lonMax}, nil
}

type Dir int

const (
	North Dir = iota
	South
	East
	West
)

func Neighbor(hash string, dir Dir) (string, error) {
	b, err := DecodeBBox(hash)
	if err != nil {
		return "", err
	}
	lat, lon := b.Center()
	dLat := (b.MaxLat - b.MinLat)
	dLon := (b.MaxLon - b.MinLon)

	switch dir {
	case North:
		lat += dLat
	case South:
		lat -= dLat
	case East:
		lon += dLon
	case West:
		lon -= dLon
	default:
		return "", errors.New("unknown dir")
	}

	// clamp latitude; wrap longitude
	lat = math.Max(-90, math.Min(90, lat))
	if lon > 180 {
		lon -= 360
	} else if lon < -180 {
		lon += 360
	}

	return Encode(lat, lon, len(hash)), nil
}

func Children(hash string) []string {
	if hash == "" {
		return nil
	}
	out := make([]string, 0, 32)
	for i := 0; i < len(base32Alphabet); i++ {
		out = append(out, hash+string(base32Alphabet[i]))
	}
	return out
}
