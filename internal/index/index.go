package index

import (
	"GeoZoneIndexService/internal/geometry"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"GeoZoneIndexService/internal/geohash"
)

var ErrZoneNotIndexed = errors.New("zone not indexed")

type GeohashIndex struct {
	mu  sync.RWMutex
	log *slog.Logger

	// level -> hash -> zone_id -> ZoneInHash
	hashZones map[int]map[string]map[ZoneID]ZoneInHash

	// zone_id -> level -> set(hash)
	zoneHashes map[ZoneID]map[int]map[string]struct{}
}

func NewGeohashIndex(l *slog.Logger) *GeohashIndex {
	if l == nil {
		l = slog.Default()
	}
	l = l.With(
		slog.String("layer", "index"),
		slog.String("component", "geohash_index"),
	)

	return &GeohashIndex{
		log:        l,
		hashZones:  make(map[int]map[string]map[ZoneID]ZoneInHash),
		zoneHashes: make(map[ZoneID]map[int]map[string]struct{}),
	}
}

func (idx *GeohashIndex) AddZone(zoneID ZoneID, poly []geometry.Coord, seed geometry.Coord) error {
	startAll := time.Now()

	l := idx.log.With(
		slog.String("op", "AddZone"),
		slog.Any("zone_id", zoneID),
		slog.Float64("seed_lat", seed.Lat),
		slog.Float64("seed_lon", seed.Lon),
		slog.Int("polygon_points", len(poly)),
	)

	pb := geometry.PolygonBBox(poly)

	l.Info("start",
		slog.Float64("bbox_min_lat", pb.MinLat),
		slog.Float64("bbox_max_lat", pb.MaxLat),
		slog.Float64("bbox_min_lon", pb.MinLon),
		slog.Float64("bbox_max_lon", pb.MaxLon),
	)

	idx.mu.Lock()
	defer idx.mu.Unlock()

	// If already exists -> overwrite via remove+add at caller, but make idempotent-ish:
	if _, ok := idx.zoneHashes[zoneID]; ok {
		l.Debug("zone already indexed, removing old hashes first")
		idx.removeLocked(zoneID)
	}

	var (
		totalVisited    int
		totalQueued     int
		totalWritten    int
		totalFull       int
		totalPartial    int
		totalOutside    int
		totalDecodeErr  int
		totalNeighborEr int
		capHitLevels    int
	)

	for p := 1; p <= 6; p++ {
		startP := time.Now()

		startHash := geohash.Encode(seed.Lat, seed.Lon, p)

		visited := make(map[string]struct{}, 1024)
		q := make([]string, 0, 1024)
		q = append(q, startHash)
		visited[startHash] = struct{}{}

		// per-level counters
		var (
			visitedCnt   int
			writtenCnt   int
			fullCnt      int
			partialCnt   int
			outsideCnt   int
			decodeErrCnt int
			neighborErr  int
			capHit       bool
		)

		cap := maxCellsByBBox(pb, p)
		neighbors := []geohash.Dir{geohash.North, geohash.South, geohash.East, geohash.West}

		for qi := 0; qi < len(q); qi++ {
			h := q[qi]
			visitedCnt++

			cell, err := geohash.DecodeBBox(h)
			if err != nil {
				decodeErrCnt++
				continue
			}
			cellB := geometry.BBox{
				MinLat: cell.MinLat, MaxLat: cell.MaxLat,
				MinLon: cell.MinLon, MaxLon: cell.MaxLon,
			}

			// hard limiter: don't go outside polygon bbox
			if !pb.Intersects(cellB) {
				continue
			}

			status := geometry.CellStatus(poly, cellB)
			if status == geometry.Outside {
				outsideCnt++
				continue
			}

			full := status == geometry.Full
			idx.writeLocked(p, h, zoneID, full)
			writtenCnt++
			if full {
				fullCnt++
			} else {
				partialCnt++
			}

			// Expand neighbors
			for _, d := range neighbors {
				nh, err := geohash.Neighbor(h, d)
				if err != nil {
					neighborErr++
					continue
				}
				if _, ok := visited[nh]; ok {
					continue
				}

				// optional extra limiter: neighbor bbox intersects polygon bbox
				nbb, err := geohash.DecodeBBox(nh)
				if err == nil {
					ncell := geometry.BBox{
						MinLat: nbb.MinLat, MaxLat: nbb.MaxLat,
						MinLon: nbb.MinLon, MaxLon: nbb.MaxLon,
					}
					if !pb.Intersects(ncell) {
						continue
					}
				}

				visited[nh] = struct{}{}
				q = append(q, nh)

				// safety: prevent pathological blowup
				if len(q) > cap {
					capHit = true
					break
				}
			}

			if capHit {
				break
			}
		}

		totalVisited += visitedCnt
		totalQueued += len(q)
		totalWritten += writtenCnt
		totalFull += fullCnt
		totalPartial += partialCnt
		totalOutside += outsideCnt
		totalDecodeErr += decodeErrCnt
		totalNeighborEr += neighborErr
		if capHit {
			capHitLevels++
		}

		idx.log.Debug("build level done",
			slog.Any("zone_id", zoneID),
			slog.Int("precision", p),
			slog.String("start_hash", startHash),
			slog.Int("cap", cap),
			slog.Bool("cap_hit", capHit),
			slog.Int("visited", visitedCnt),
			slog.Int("queue_len", len(q)),
			slog.Int("written", writtenCnt),
			slog.Int("full", fullCnt),
			slog.Int("partial", partialCnt),
			slog.Int("outside", outsideCnt),
			slog.Int("decode_err", decodeErrCnt),
			slog.Int("neighbor_err", neighborErr),
			slog.Int64("duration_ms", time.Since(startP).Milliseconds()),
		)

		if capHit {
			idx.log.Warn("safety cap hit; build truncated at this precision",
				slog.Any("zone_id", zoneID),
				slog.Int("precision", p),
				slog.Int("cap", cap),
				slog.Int("queue_len", len(q)),
			)
		}
	}

	l.Info("done",
		slog.Int("total_visited", totalVisited),
		slog.Int("total_queue", totalQueued),
		slog.Int("total_written", totalWritten),
		slog.Int("total_full", totalFull),
		slog.Int("total_partial", totalPartial),
		slog.Int("total_outside", totalOutside),
		slog.Int("total_decode_err", totalDecodeErr),
		slog.Int("total_neighbor_err", totalNeighborEr),
		slog.Int("cap_hit_levels", capHitLevels),
		slog.Int64("duration_ms", time.Since(startAll).Milliseconds()),
	)

	return nil
}

func (idx *GeohashIndex) RemoveZone(zoneID ZoneID) error {
	start := time.Now()
	l := idx.log.With(slog.String("op", "RemoveZone"), slog.Any("zone_id", zoneID))
	l.Info("start")

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if _, ok := idx.zoneHashes[zoneID]; !ok {
		l.Debug("zone not indexed")
		return ErrZoneNotIndexed
	}

	// counters for debug (НЕ меняем логику removeLocked, просто посчитаем до удаления)
	var (
		hashRefs int
	)
	for _, set := range idx.zoneHashes[zoneID] {
		hashRefs += len(set)
	}

	idx.removeLocked(zoneID)

	l.Info("done",
		slog.Int("hash_refs", hashRefs),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return nil
}

func (idx *GeohashIndex) UpdateZone(zoneID ZoneID, poly []geometry.Coord, seed geometry.Coord) error {
	idx.log.Debug("UpdateZone -> AddZone (remove+add is handled inside AddZone if present)",
		slog.Any("zone_id", zoneID),
	)
	return idx.AddZone(zoneID, poly, seed)
}

func (idx *GeohashIndex) QueryHashes(lat, lon float64) (accepted map[ZoneID]struct{}, candidates map[ZoneID]struct{}) {
	start := time.Now()

	accepted = make(map[ZoneID]struct{})
	candidates = make(map[ZoneID]struct{})

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	var (
		levelsHit  int
		fullHits   int
		partialHit int
	)

	for p := 1; p <= 6; p++ {
		h := geohash.Encode(lat, lon, p)
		lvl, ok := idx.hashZones[p]
		if !ok {
			continue
		}
		zs, ok := lvl[h]
		if !ok {
			continue
		}
		levelsHit++
		for zid, st := range zs {
			if _, ok := accepted[zid]; ok {
				continue
			}
			if st.Full {
				accepted[zid] = struct{}{}
				fullHits++
				continue
			}
			candidates[zid] = struct{}{}
			partialHit++
		}
	}

	for zid := range accepted {
		delete(candidates, zid)
	}

	idx.log.Debug("QueryHashes done",
		slog.Float64("lat", lat),
		slog.Float64("lon", lon),
		slog.Int("levels_hit", levelsHit),
		slog.Int("accepted", len(accepted)),
		slog.Int("candidates", len(candidates)),
		slog.Int("full_hits", fullHits),
		slog.Int("partial_hits", partialHit),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return accepted, candidates
}

func (idx *GeohashIndex) writeLocked(level int, hash string, zoneID ZoneID, full bool) {
	lvl, ok := idx.hashZones[level]
	if !ok {
		lvl = make(map[string]map[ZoneID]ZoneInHash)
		idx.hashZones[level] = lvl
	}
	zmap, ok := lvl[hash]
	if !ok {
		zmap = make(map[ZoneID]ZoneInHash)
		lvl[hash] = zmap
	}

	// Full must override Partial (логика как была)
	if existing, ok := zmap[zoneID]; ok {
		if existing.Full {
			// already full
		} else if full {
			zmap[zoneID] = ZoneInHash{Full: true}
		}
	} else {
		zmap[zoneID] = ZoneInHash{Full: full}
	}

	zh, ok := idx.zoneHashes[zoneID]
	if !ok {
		zh = make(map[int]map[string]struct{})
		idx.zoneHashes[zoneID] = zh
	}
	set, ok := zh[level]
	if !ok {
		set = make(map[string]struct{})
		zh[level] = set
	}
	set[hash] = struct{}{}
}

func (idx *GeohashIndex) removeLocked(zoneID ZoneID) {
	zh := idx.zoneHashes[zoneID]
	for level, set := range zh {
		lvl := idx.hashZones[level]
		for h := range set {
			zmap, ok := lvl[h]
			if !ok {
				continue
			}
			delete(zmap, zoneID)
			if len(zmap) == 0 {
				delete(lvl, h)
			}
		}
		if len(lvl) == 0 {
			delete(idx.hashZones, level)
		}
	}
	delete(idx.zoneHashes, zoneID)
}

func maxCellsByBBox(pb geometry.BBox, precision int) int {
	area := math.Abs((pb.MaxLat-pb.MinLat)*(pb.MaxLon-pb.MinLon)) + 1e-9
	base := 5000
	switch precision {
	case 1:
		base = 2000
	case 2:
		base = 4000
	case 3:
		base = 12000
	case 4:
		base = 30000
	case 5:
		base = 80000
	case 6:
		base = 200000
	}
	return int(float64(base) * math.Min(20, 1+area*5))
}
