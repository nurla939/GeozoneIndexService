package index

import (
	_interface "GeoZoneIndexService/internal/domain/interface"
	"GeoZoneIndexService/internal/zonestore"
	"log/slog"
	"sync"
)

type IndexManager struct {
	mu   sync.RWMutex
	data map[zonestore.UserID]*GeohashIndex
	log  *slog.Logger
}

func NewIndexManager(l *slog.Logger) *IndexManager {
	if l == nil {
		l = slog.Default()
	}
	l = l.With(
		slog.String("layer", "index"),
		slog.String("component", "index_manager"),
	)

	return &IndexManager{
		data: make(map[zonestore.UserID]*GeohashIndex),
		log:  l,
	}
}

// Get возвращает интерфейс (порт), а не конкретный тип.
// Но фактически отдаём *GeohashIndex, который реализует _interface.GeohashIndex.
func (m *IndexManager) Get(userID zonestore.UserID) _interface.GeohashIndex {
	m.mu.RLock()
	idx, ok := m.data[userID]
	m.mu.RUnlock()
	if ok {
		m.log.Debug("get existing index", slog.Any("user_id", userID))
		return idx
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// double check
	if idx, ok := m.data[userID]; ok {
		m.log.Debug("get existing index (after lock)", slog.Any("user_id", userID))
		return idx
	}

	userLogger := m.log.With(slog.Any("user_id", userID))
	idx = NewGeohashIndex(userLogger)

	m.data[userID] = idx

	m.log.Info("created new user index",
		slog.Any("user_id", userID),
		slog.Int("total_users", len(m.data)),
	)

	return idx
}
