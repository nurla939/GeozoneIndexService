package zonestore

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type MemoryStore struct {
	mu   sync.RWMutex
	data map[UserID]map[ZoneID]Zone
	log  *slog.Logger
}

func NewMemoryStore(l *slog.Logger) *MemoryStore {
	if l == nil {
		l = slog.Default()
	}

	l = l.With(
		slog.String("layer", "store"),
		slog.String("component", "zonestore_memory"),
	)

	return &MemoryStore{
		data: make(map[UserID]map[ZoneID]Zone),
		log:  l,
	}
}

func (s *MemoryStore) Save(_ context.Context, userID UserID, z Zone) error {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "Save"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", z.ID),
		slog.Int("polygon_points", len(z.Polygon)),
	)

	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.data[userID]
	if !ok {
		m = make(map[ZoneID]Zone)
		s.data[userID] = m

		s.log.Info("created user zone bucket",
			slog.Any("user_id", userID),
			slog.Int("total_users", len(s.data)),
		)
	}

	_, existed := m[z.ID]
	m[z.ID] = z

	if existed {
		l.Debug("zone overwritten",
			slog.Int("user_zones_count", len(m)),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	} else {
		l.Debug("zone saved",
			slog.Int("user_zones_count", len(m)),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	}

	return nil
}

func (s *MemoryStore) Get(_ context.Context, userID UserID, zoneID ZoneID) (Zone, error) {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "Get"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", zoneID),
	)

	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.data[userID]
	if !ok {
		l.Debug("user bucket not found",
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return Zone{}, ErrNotFound
	}

	z, ok := m[zoneID]
	if !ok {
		l.Debug("zone not found",
			slog.Int("user_zones_count", len(m)),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return Zone{}, ErrNotFound
	}

	l.Debug("zone found",
		slog.Int("user_zones_count", len(m)),
		slog.Int("polygon_points", len(z.Polygon)),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return z, nil
}

func (s *MemoryStore) Delete(_ context.Context, userID UserID, zoneID ZoneID) error {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "Delete"),
		slog.Any("user_id", userID),
		slog.Any("zone_id", zoneID),
	)

	s.mu.Lock()
	defer s.mu.Unlock()

	m, ok := s.data[userID]
	if !ok {
		l.Debug("user bucket not found",
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return ErrNotFound
	}
	if _, ok := m[zoneID]; !ok {
		l.Debug("zone not found",
			slog.Int("user_zones_count", len(m)),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return ErrNotFound
	}

	delete(m, zoneID)

	// если у пользователя не осталось зон — удаляем bucket
	if len(m) == 0 {
		delete(s.data, userID)

		s.log.Info("deleted user zone bucket (empty)",
			slog.Any("user_id", userID),
			slog.Int("total_users", len(s.data)),
		)

		l.Debug("zone deleted; user bucket removed",
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return nil
	}

	l.Debug("zone deleted",
		slog.Int("user_zones_count", len(m)),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return nil
}

func (s *MemoryStore) List(_ context.Context, userID UserID) ([]Zone, error) {
	start := time.Now()

	l := s.log.With(
		slog.String("op", "List"),
		slog.Any("user_id", userID),
	)

	s.mu.RLock()
	defer s.mu.RUnlock()

	m, ok := s.data[userID]
	if !ok {
		l.Debug("user bucket not found",
			slog.Int("count", 0),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
		return nil, nil
	}

	out := make([]Zone, 0, len(m))
	for _, z := range m {
		out = append(out, z)
	}

	l.Debug("zones listed",
		slog.Int("count", len(out)),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)

	return out, nil
}
