package zonestore

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("zone not found")

type Store interface {
	Save(ctx context.Context, userID UserID, z Zone) error
	Get(ctx context.Context, userID UserID, zoneID ZoneID) (Zone, error)
	Delete(ctx context.Context, userID UserID, zoneID ZoneID) error
	List(ctx context.Context, userID UserID) ([]Zone, error)
}
