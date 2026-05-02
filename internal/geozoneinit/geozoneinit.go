// internal/geozoneinit/geozoneinit.go
package geozoneinit

import (
	_interface "GeoZoneIndexService/internal/domain/interface"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"GeoZoneIndexService/internal/geometry"
	"GeoZoneIndexService/internal/zonestore"
)

const (
	ZoneTypePolygon = 2
	ZoneTypeCircle  = 1
)

type InitStats struct {
	UsersTotal int
	UsersOK    int
	UsersFail  int

	ZonesTotal   int
	ZonesCreated int
	ZonesSkipped int

	Took time.Duration
}

type Init struct {
	db  *pgxpool.Pool
	uc  _interface.Service
	log *slog.Logger
}

func New(db *pgxpool.Pool, uc _interface.Service, log *slog.Logger) *Init {
	l := log
	if l == nil {
		l = slog.Default()
	}
	return &Init{db: db, uc: uc, log: l}
}

// InitAll: loads geozones for all users and creates them via usecase.
func (i *Init) InitAll(ctx context.Context) error {
	start := time.Now()
	i.log.DebugContext(ctx, "InitAll: start")

	rows, err := i.db.Query(ctx, `SELECT id FROM auth_user`)
	if err != nil {
		i.log.ErrorContext(ctx, "InitAll: select users failed", slog.String("err", err.Error()))
		return fmt.Errorf("select users: %w", err)
	}
	defer rows.Close()

	var st InitStats

	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			i.log.ErrorContext(ctx, "InitAll: scan user id failed", slog.String("err", err.Error()))
			return fmt.Errorf("scan user id: %w", err)
		}

		st.UsersTotal++

		i.log.DebugContext(ctx, "InitAll: init user", slog.Int64("user_id", uid))

		total, created, skipped, uerr := i.InitUser(ctx, uid)
		st.ZonesTotal += total
		st.ZonesCreated += created
		st.ZonesSkipped += skipped

		if uerr != nil {
			// НЕ валим весь init по одному пользователю
			st.UsersFail++
			i.log.ErrorContext(ctx, "InitAll: init user failed (skipped)",
				slog.Int64("user_id", uid),
				slog.String("err", uerr.Error()),
				slog.Int("user_total", total),
				slog.Int("user_created", created),
				slog.Int("user_skipped", skipped),
			)
			continue
		}
		st.UsersOK++
	}

	if err := rows.Err(); err != nil {
		i.log.ErrorContext(ctx, "InitAll: users rows err", slog.String("err", err.Error()))
		return fmt.Errorf("users rows err: %w", err)
	}

	st.Took = time.Since(start)

	i.log.InfoContext(ctx, "InitAll: summary",
		slog.Int("users_total", st.UsersTotal),
		slog.Int("users_ok", st.UsersOK),
		slog.Int("users_fail", st.UsersFail),
		slog.Int("zones_total", st.ZonesTotal),
		slog.Int("zones_created", st.ZonesCreated),
		slog.Int("zones_skipped", st.ZonesSkipped),
		slog.Duration("took", st.Took),
	)

	return nil
}

// InitByGeoZoneID: finds all owners of this geozone and re-inits their zones via usecase.
func (i *Init) InitByGeoZoneID(ctx context.Context, geoZoneID int64) error {
	start := time.Now()
	i.log.DebugContext(ctx, "InitByGeoZoneID: start", slog.Int64("geozone_id", geoZoneID))

	rows, err := i.db.Query(ctx,
		`SELECT user_id
		   FROM main_geozones_creator
		  WHERE geozones_id = $1`,
		geoZoneID,
	)
	if err != nil {
		i.log.ErrorContext(ctx, "InitByGeoZoneID: select users failed",
			slog.Int64("geozone_id", geoZoneID),
			slog.String("err", err.Error()),
		)
		return fmt.Errorf("select users by geozone_id=%d: %w", geoZoneID, err)
	}
	defer rows.Close()

	var st InitStats

	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			i.log.ErrorContext(ctx, "InitByGeoZoneID: scan user_id failed", slog.String("err", err.Error()))
			return fmt.Errorf("scan user_id: %w", err)
		}

		st.UsersTotal++

		i.log.DebugContext(ctx, "InitByGeoZoneID: init user",
			slog.Int64("geozone_id", geoZoneID),
			slog.Int64("user_id", uid),
		)

		total, created, skipped, uerr := i.InitUser(ctx, uid)
		st.ZonesTotal += total
		st.ZonesCreated += created
		st.ZonesSkipped += skipped

		if uerr != nil {
			st.UsersFail++
			i.log.ErrorContext(ctx, "InitByGeoZoneID: init user failed (skipped)",
				slog.Int64("geozone_id", geoZoneID),
				slog.Int64("user_id", uid),
				slog.String("err", uerr.Error()),
				slog.Int("user_total", total),
				slog.Int("user_created", created),
				slog.Int("user_skipped", skipped),
			)
			continue
		}
		st.UsersOK++
	}

	if err := rows.Err(); err != nil {
		i.log.ErrorContext(ctx, "InitByGeoZoneID: creators rows err",
			slog.Int64("geozone_id", geoZoneID),
			slog.String("err", err.Error()),
		)
		return fmt.Errorf("creators rows err: %w", err)
	}

	st.Took = time.Since(start)

	i.log.InfoContext(ctx, "InitByGeoZoneID: summary",
		slog.Int64("geozone_id", geoZoneID),
		slog.Int("users_total", st.UsersTotal),
		slog.Int("users_ok", st.UsersOK),
		slog.Int("users_fail", st.UsersFail),
		slog.Int("zones_total", st.ZonesTotal),
		slog.Int("zones_created", st.ZonesCreated),
		slog.Int("zones_skipped", st.ZonesSkipped),
		slog.Duration("took", st.Took),
	)

	return nil
}

// InitUser: loads polygons + circles for given user and creates them via usecase.
func (i *Init) InitUser(ctx context.Context, userID int64) (total, created, skipped int, err error) {
	start := time.Now()
	i.log.DebugContext(ctx, "InitUser: start", slog.Int64("user_id", userID))

	rows, qerr := i.db.Query(ctx,
		`SELECT gz.id, gz.type_id, gz.coord, gz.radius, (gz.radius IS NULL) as radius_is_null
		   FROM main_geozones_creator gc
		   JOIN main_geozones gz ON gz.id = gc.geozones_id
		  WHERE gc.user_id = $1`,
		userID,
	)
	if qerr != nil {
		i.log.ErrorContext(ctx, "InitUser: select zones failed",
			slog.Int64("user_id", userID),
			slog.String("err", qerr.Error()),
		)
		return total, created, skipped, fmt.Errorf("select zones for user_id=%d: %w", userID, qerr)
	}
	defer rows.Close()

	for rows.Next() {
		total++

		var (
			geoID        int64
			typeID       int
			coordAny     any
			radius       float64
			radiusIsNull bool
		)

		if serr := rows.Scan(&geoID, &typeID, &coordAny, &radius, &radiusIsNull); serr != nil {
			i.log.ErrorContext(ctx, "InitUser: scan zone row failed",
				slog.Int64("user_id", userID),
				slog.String("err", serr.Error()),
			)
			return total, created, skipped, fmt.Errorf("scan zone row: %w", serr)
		}

		i.log.DebugContext(ctx, "InitUser: zone row",
			slog.Int64("user_id", userID),
			slog.Int64("zone_id", geoID),
			slog.Int("type_id", typeID),
			slog.Float64("radius", radius),
			slog.Bool("radius_is_null", radiusIsNull),
			slog.String("coord_go_type", fmt.Sprintf("%T", coordAny)),
		)

		// Для диагностики формата coord (оставь на время, потом можно убрать)
		if b, merr := json.Marshal(coordAny); merr == nil {
			i.log.DebugContext(ctx, "InitUser: coord raw json",
				slog.Int64("zone_id", geoID),
				slog.String("coord_raw", string(b)),
			)
		}

		z := zonestore.Zone{
			ID: zonestore.ZoneID(fmt.Sprint(geoID)),
		}

		switch typeID {
		case ZoneTypePolygon:
			poly, derr := decodePolygonCoord(coordAny)
			if derr != nil {
				// НЕ валим весь init, пропускаем битую зону
				skipped++
				i.log.ErrorContext(ctx, "InitUser: decode polygon coord failed (skipped)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.String("err", derr.Error()),
				)
				continue
			}

			if len(poly) < 3 {
				skipped++
				i.log.DebugContext(ctx, "InitUser: skip broken polygon (<3 points)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.Int("points", len(poly)),
				)
				continue
			}

			z.Polygon = poly

			if uerr := i.uc.CreateZone(ctx, zonestore.UserID(fmt.Sprint(userID)), z, ZoneTypePolygon, 0); uerr != nil {
				// usecase ошибка — не убиваем init полностью
				skipped++
				i.log.ErrorContext(ctx, "InitUser: usecase.CreateZone polygon failed (skipped)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.String("err", uerr.Error()),
				)
				continue
			}
			created++

		case ZoneTypeCircle:
			// radius NULL/0 — пропускаем
			if radiusIsNull || radius <= 0 {
				skipped++
				i.log.DebugContext(ctx, "InitUser: skip broken circle (radius is null/<=0)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.Float64("radius", radius),
					slog.Bool("radius_is_null", radiusIsNull),
				)
				continue
			}

			center, derr := decodePointCoord(coordAny)
			if derr != nil {
				skipped++
				i.log.ErrorContext(ctx, "InitUser: decode circle center failed (skipped)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.String("err", derr.Error()),
				)
				continue
			}

			// Центр кладём как один Coord (Polygon[0]), радиус отдельным аргументом.
			z.Polygon = []geometry.Coord{center}

			if uerr := i.uc.CreateZone(ctx, zonestore.UserID(fmt.Sprint(userID)), z, ZoneTypeCircle, radius); uerr != nil {
				skipped++
				i.log.ErrorContext(ctx, "InitUser: usecase.CreateZone circle failed (skipped)",
					slog.Int64("user_id", userID),
					slog.Int64("zone_id", geoID),
					slog.String("err", uerr.Error()),
				)
				continue
			}
			created++

		default:
			skipped++
			i.log.DebugContext(ctx, "InitUser: skip unknown zone type",
				slog.Int64("user_id", userID),
				slog.Int64("zone_id", geoID),
				slog.Int("type_id", typeID),
			)
			continue
		}
	}

	if rerr := rows.Err(); rerr != nil {
		i.log.ErrorContext(ctx, "InitUser: zones rows err",
			slog.Int64("user_id", userID),
			slog.String("err", rerr.Error()),
		)
		return total, created, skipped, fmt.Errorf("zones rows err: %w", rerr)
	}

	i.log.DebugContext(ctx, "InitUser: done",
		slog.Int64("user_id", userID),
		slog.Int("total", total),
		slog.Int("created", created),
		slog.Int("skipped", skipped),
		slog.Duration("took", time.Since(start)),
	)

	return total, created, skipped, nil
}

/*
Polygon formats supported:
1) [[lon,lat],[lon,lat],...]
2) [[[lon,lat],[lon,lat],...]]                  // one ring
3) {"type":"Polygon","coordinates":[[[lon,lat],...]]}
4) {"type":"MultiPolygon","coordinates":[[[[lon,lat],...]]]}

NB: берём только первый ring (без дыр), и для multipolygon только первый полигон.
*/
func decodePolygonCoord(v any) ([]geometry.Coord, error) {
	root, err := normalizeAny(v)
	if err != nil {
		return nil, err
	}

	// GeoJSON object?
	if m, ok := root.(map[string]any); ok {
		coords, ok := m["coordinates"]
		if !ok {
			return nil, errors.New("geojson missing coordinates")
		}
		return decodePolygonCoord(coords)
	}

	arr, ok := root.([]any)
	if !ok {
		return nil, fmt.Errorf("polygon coord must be array, got %T", root)
	}

	// Case 1: [[lon,lat],...]
	if len(arr) > 0 && isPair(arr[0]) {
		return decodePairsToPoly(arr)
	}

	// Case 2: [[[lon,lat],...]] -> take first ring
	if len(arr) > 0 {
		if ring, ok := arr[0].([]any); ok && len(ring) > 0 && isPair(ring[0]) {
			return decodePairsToPoly(ring)
		}
	}

	// Case 3: MultiPolygon -> take first polygon->first ring
	// [[[[lon,lat],...]]]
	if len(arr) > 0 {
		if poly0, ok := arr[0].([]any); ok && len(poly0) > 0 {
			if ring0, ok := poly0[0].([]any); ok && len(ring0) > 0 && isPair(ring0[0]) {
				return decodePairsToPoly(ring0)
			}
		}
	}

	return nil, errors.New("unsupported polygon coord nesting")
}

/*
Point formats supported:
1) [lon,lat]
2) [[lon,lat]]                   // wrapper
3) {"type":"Point","coordinates":[lon,lat]}
4) {"coordinates":[lon,lat]}     // type omitted
*/
func decodePointCoord(v any) (geometry.Coord, error) {
	root, err := normalizeAny(v)
	if err != nil {
		return geometry.Coord{}, err
	}

	// GeoJSON object?
	if m, ok := root.(map[string]any); ok {
		coords, ok := m["coordinates"]
		if !ok {
			return geometry.Coord{}, errors.New("geojson missing coordinates")
		}
		return decodePointCoord(coords)
	}

	arr, ok := root.([]any)
	if !ok {
		return geometry.Coord{}, fmt.Errorf("point coord must be array, got %T", root)
	}

	// [lon,lat]
	if len(arr) >= 2 {
		if lon, ok1 := toFloat64(arr[0]); ok1 {
			if lat, ok2 := toFloat64(arr[1]); ok2 {
				return geometry.Coord{Lon: lon, Lat: lat}, nil
			}
		}
	}

	// [[lon,lat]]
	if len(arr) == 1 {
		if inner, ok := arr[0].([]any); ok && len(inner) >= 2 {
			lon, ok1 := toFloat64(inner[0])
			lat, ok2 := toFloat64(inner[1])
			if ok1 && ok2 {
				return geometry.Coord{Lon: lon, Lat: lat}, nil
			}
			return geometry.Coord{}, fmt.Errorf("point coord bad numbers: %T %T", inner[0], inner[1])
		}
	}

	return geometry.Coord{}, errors.New("unsupported point coord nesting")
}

func normalizeAny(v any) (any, error) {
	switch t := v.(type) {
	case []byte:
		var out any
		if err := json.Unmarshal(t, &out); err != nil {
			// если это не json-байты — оставляем как есть
			return v, nil
		}
		return out, nil

	case string:
		var out any
		if err := json.Unmarshal([]byte(t), &out); err != nil {
			return v, nil
		}
		return out, nil

	default:
		// pgx часто даёт уже готовые []interface{} / map[...] — нормализуем через json
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("normalize marshal: %w", err)
		}
		var out any
		if err := json.Unmarshal(b, &out); err != nil {
			return nil, fmt.Errorf("normalize unmarshal: %w", err)
		}
		return out, nil
	}
}

func isPair(v any) bool {
	a, ok := v.([]any)
	if !ok || len(a) < 2 {
		return false
	}
	_, ok1 := toFloat64(a[0])
	_, ok2 := toFloat64(a[1])
	return ok1 && ok2
}

func decodePairsToPoly(arr []any) ([]geometry.Coord, error) {
	poly := make([]geometry.Coord, 0, len(arr))
	for _, item := range arr {
		pair, ok := item.([]any)
		if !ok || len(pair) < 2 {
			continue
		}
		lon, ok1 := toFloat64(pair[0])
		lat, ok2 := toFloat64(pair[1])
		if !ok1 || !ok2 {
			continue
		}
		poly = append(poly, geometry.Coord{Lon: lon, Lat: lat})
	}
	return poly, nil
}

func toFloat64(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true

	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case int32:
		return float64(x), true
	case int16:
		return float64(x), true
	case int8:
		return float64(x), true

	case uint:
		return float64(x), true
	case uint64:
		return float64(x), true
	case uint32:
		return float64(x), true
	case uint16:
		return float64(x), true
	case uint8:
		return float64(x), true

	case json.Number:
		f, err := x.Float64()
		return f, err == nil

	default:
		return 0, false
	}
}
