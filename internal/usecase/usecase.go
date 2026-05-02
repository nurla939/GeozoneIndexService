package usecase

import (
	_interface "GeoZoneIndexService/internal/domain/interface"
	"GeoZoneIndexService/internal/geometry"
	"context"
	"log/slog"
	"sort"
	"time"

	"GeoZoneIndexService/internal/zonestore"
)

type Service struct {
	store  _interface.ZoneStore
	idxMgr _interface.IndexManager
	log    *slog.Logger
}

func New(store _interface.ZoneStore, idxMgr _interface.IndexManager, logger *slog.Logger) *Service {

	// Назначаем "слой" + базовые атрибуты сервиса
	l := logger.With(
		slog.String("layer", "usecase"),
		slog.String("component", "geozone_index_service"),
	)

	return &Service{
		store:  store,
		idxMgr: idxMgr,
		log:    l,
	}
}

func (s *Service) CreateZone(ctx context.Context, userID zonestore.UserID, z zonestore.Zone, Type int, Radius float64) error {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "CreateZone"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", z.ID),
	)

	l.Info("start")
	if Type == 1 {
		z.Polygon = geometry.CircleToPolygon(z.Polygon[0], Radius, 64)
	}
	if err := s.store.Save(ctx, userID, z); err != nil {
		l.Error("store save failed",
			slog.String("err", err.Error()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return err
	}

	seed := z.SeedPoint()
	seedCoord := geometry.Coord{Lon: seed.Lon, Lat: seed.Lat}

	l.Debug("building index",
		slog.Float64("seed_lon", seedCoord.Lon),
		slog.Float64("seed_lat", seedCoord.Lat),
		slog.Int("polygon_points", len(z.Polygon)),
	)

	err := s.idxMgr.Get(userID).AddZone(z.ID, z.Polygon, seedCoord)
	if err != nil {
		l.Error("index add failed",
			slog.String("err", err.Error()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return err
	}

	l.Info("done",
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return nil
}

func (s *Service) UpdateZone(ctx context.Context, userID zonestore.UserID, z zonestore.Zone, Type int, Radius float64) error {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "UpdateZone"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", z.ID),
	)

	l.Info("start")
	if Type == 1 {
		z.Polygon = geometry.CircleToPolygon(z.Polygon[0], Radius, 64)
	}
	// Remove old index first (fast by reverse index)
	// ignore if not found
	if err := s.idxMgr.Get(userID).RemoveZone(z.ID); err != nil {
		// Важно: на апдейте это не критично, но для дебага полезно знать
		l.Debug("index remove (old) returned error (ignored for update)",
			slog.String("err", err.Error()),
		)
	} else {
		l.Debug("index remove (old) ok")
	}

	if err := s.store.Save(ctx, userID, z); err != nil {
		l.Error("store save failed",
			slog.String("err", err.Error()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return err
	}

	seed := z.SeedPoint()
	seedCoord := geometry.Coord{Lon: seed.Lon, Lat: seed.Lat}

	l.Debug("rebuilding index",
		slog.Float64("seed_lon", seedCoord.Lon),
		slog.Float64("seed_lat", seedCoord.Lat),
		slog.Int("polygon_points", len(z.Polygon)),
	)

	if err := s.idxMgr.Get(userID).AddZone(z.ID, z.Polygon, seedCoord); err != nil {
		l.Error("index add (new) failed",
			slog.String("err", err.Error()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return err
	}

	l.Info("done",
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return nil
}

func (s *Service) DeleteZone(ctx context.Context, userID zonestore.UserID, zoneID zonestore.ZoneID) error {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "DeleteZone"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", zoneID),
	)

	l.Info("start")

	// ignore if not found, but log for debug
	if err := s.idxMgr.Get(userID).RemoveZone(zoneID); err != nil {
		l.Debug("index remove returned error (ignored for delete)",
			slog.String("err", err.Error()),
		)
	} else {
		l.Debug("index remove ok")
	}

	if err := s.store.Delete(ctx, userID, zoneID); err != nil {
		l.Error("store delete failed",
			slog.String("err", err.Error()),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return err
	}

	l.Info("done",
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
	return nil
}

func (s *Service) QueryPoint(ctx context.Context, userID zonestore.UserID, lat, lon float64) ([]zonestore.ZoneID, error) {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "QueryPoint"),
		slog.Any("user_id", userID),
		slog.Float64("lat", lat),
		slog.Float64("lon", lon),
	)

	l.Info("start")

	acc, cand := s.idxMgr.Get(userID).QueryHashes(lat, lon)

	l.Debug("index query result",
		slog.Int("accepted_count", len(acc)),
		slog.Int("candidates_count", len(cand)),
	)

	// Final p6 точная проверка для candidates
	var (
		pipAdded     int
		storeMiss    int
		pipChecked   int
		candAccepted int
	)

	for zid := range cand {
		// early skip: if already accepted, no need to read store
		if _, ok := acc[zid]; ok {
			candAccepted++
			continue
		}

		z, err := s.store.Get(ctx, userID, zid)
		if err != nil {
			// zone could have been deleted between index & store
			storeMiss++
			l.Debug("store get failed for candidate (skipped)",
				slog.Any("zone_id", zid),
				slog.String("err", err.Error()),
			)
			continue
		}

		pipChecked++
		if geometry.PointInPolygon(z.Polygon, geometry.Coord{Lon: lon, Lat: lat}) {
			acc[zid] = struct{}{}
			pipAdded++
		}
	}

	out := make([]zonestore.ZoneID, 0, len(acc))
	for zid := range acc {
		out = append(out, zid)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })

	l.Info("done",
		slog.Int("accepted_count", len(out)),
		slog.Int("index_accepted_initial", len(acc)-pipAdded), // приблизительно, но полезно
		slog.Int("pip_checked", pipChecked),
		slog.Int("pip_added", pipAdded),
		slog.Int("store_miss", storeMiss),
		slog.Int("candidates_skipped_already_accepted", candAccepted),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return out, nil
}
