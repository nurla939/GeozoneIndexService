package httpapi

import (
	_interface "GeoZoneIndexService/internal/domain/interface"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"GeoZoneIndexService/internal/zonestore"
)

type Handler struct {
	svc _interface.Service
	log *slog.Logger
}

func NewHandler(svc _interface.Service, l *slog.Logger) *Handler {
	if l == nil {
		l = slog.Default()
	}
	l = l.With(
		slog.String("layer", "http"),
		slog.String("component", "handler"),
	)
	return &Handler{svc: svc, log: l}
}

func (h *Handler) CreateZone(c *gin.Context) {
	userID := parseUserID(c.Param("user_id"))
	if userID == "" {
		h.badRequest(c, "user_id is required")
		return
	}

	var req CreateZoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.badRequest(c, "invalid json body")
		return
	}

	z, err := req.toZone()
	if err != nil {
		h.badRequest(c, err.Error())
		return
	}

	h.log.Info("http CreateZone",
		slog.Any("user_id", userID),
		slog.Any("zone_id", z.ID),
		slog.Int("polygon_points", len(z.Polygon)),
	)

	if err := h.svc.CreateZone(c.Request.Context(), userID, z, req.Type, req.Radius); err != nil {
		h.log.Error("CreateZone failed",
			slog.Any("user_id", userID),
			slog.Any("zone_id", z.ID),
			slog.String("err", err.Error()),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusCreated, CreateZoneResponse{ZoneID: string(z.ID)})
}

func (h *Handler) UpdateZone(c *gin.Context) {
	userID := parseUserID(c.Param("user_id"))
	if userID == "" {
		h.badRequest(c, "user_id is required")
		return
	}

	zoneID := parseZoneID(c.Param("zone_id"))
	if zoneID == "" {
		h.badRequest(c, "zone_id is required")
		return
	}

	var req UpdateZoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		h.badRequest(c, "invalid json body")
		return
	}

	poly, err := req.toPolygon()
	if err != nil {
		h.badRequest(c, err.Error())
		return
	}

	z := zonestore.Zone{
		ID:      zoneID,
		Polygon: poly,
	}

	h.log.Info("http UpdateZone",
		slog.Any("user_id", userID),
		slog.Any("zone_id", zoneID),
		slog.Int("polygon_points", len(poly)),
	)

	if err := h.svc.UpdateZone(c.Request.Context(), userID, z, req.Type, req.Radius); err != nil {
		h.log.Error("UpdateZone failed",
			slog.Any("user_id", userID),
			slog.Any("zone_id", zoneID),
			slog.String("err", err.Error()),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) DeleteZone(c *gin.Context) {
	userID := parseUserID(c.Param("user_id"))
	if userID == "" {
		h.badRequest(c, "user_id is required")
		return
	}

	zoneID := parseZoneID(c.Param("zone_id"))
	if zoneID == "" {
		h.badRequest(c, "zone_id is required")
		return
	}

	h.log.Info("http DeleteZone",
		slog.Any("user_id", userID),
		slog.Any("zone_id", zoneID),
	)

	err := h.svc.DeleteZone(c.Request.Context(), userID, zoneID)
	if err != nil {
		// у тебя ErrNotFound в store есть — если хочешь, можно маппить на 404
		if errors.Is(err, zonestore.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}

		h.log.Error("DeleteZone failed",
			slog.Any("user_id", userID),
			slog.Any("zone_id", zoneID),
			slog.String("err", err.Error()),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) QueryPoint(c *gin.Context) {
	userID := parseUserID(c.Param("user_id"))
	if userID == "" {
		h.badRequest(c, "user_id is required")
		return
	}

	lat, err := parseFloatQuery(c, "lat")
	if err != nil {
		h.badRequest(c, "lat is required and must be number")
		return
	}
	lon, err := parseFloatQuery(c, "lon")
	if err != nil {
		h.badRequest(c, "lon is required and must be number")
		return
	}

	h.log.Info("http QueryPoint",
		slog.Any("user_id", userID),
		slog.Float64("lat", lat),
		slog.Float64("lon", lon),
	)

	zones, err := h.svc.QueryPoint(c.Request.Context(), userID, lat, lon)
	if err != nil {
		h.log.Error("QueryPoint failed",
			slog.Any("user_id", userID),
			slog.Float64("lat", lat),
			slog.Float64("lon", lon),
			slog.String("err", err.Error()),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
		return
	}

	out := make([]string, 0, len(zones))
	for _, zid := range zones {
		out = append(out, string(zid))
	}

	c.JSON(http.StatusOK, ContainsResponse{Zones: out})
}

func (h *Handler) badRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, gin.H{"error": msg})
}

// helpers

func parseUserID(s string) zonestore.UserID {
	// user_id у нас string, просто приводим
	return zonestore.UserID(s)
}

func parseZoneID(s string) zonestore.ZoneID {
	return zonestore.ZoneID(s)
}

func parseFloatQuery(c *gin.Context, key string) (float64, error) {
	raw := c.Query(key)
	if raw == "" {
		return 0, errors.New("missing")
	}
	return strconv.ParseFloat(raw, 64)
}
