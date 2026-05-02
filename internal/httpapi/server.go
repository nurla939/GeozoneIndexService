package httpapi

import (
	_interface "GeoZoneIndexService/internal/domain/interface"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type Server struct {
	httpServer *http.Server
	log        *slog.Logger
}

type Options struct {
	Addr   string
	Logger *slog.Logger
}

func New(svc _interface.Service, opt Options) *Server {
	l := opt.Logger
	if l == nil {
		l = slog.Default()
	}
	l = l.With(
		slog.String("layer", "http"),
		slog.String("component", "gin"),
	)

	// Gin mode: debug/release можно управлять через env, но мы не лезем в конфиг
	// gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{
			"http://localhost:5173",
			"http://88.204.128.74",
		},
		AllowMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"OPTIONS",
		},
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			"Authorization",
			"X-Requested-With",
		},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	// Middleware: recovery + slog
	r.Use(GinRecovery(l))
	r.Use(GinSlogLogger(l))

	h := NewHandler(svc, l)

	api := r.Group("/")
	{
		api.POST("/users/:user_id/zones", h.CreateZone)
		api.PUT("/users/:user_id/zones/:zone_id", h.UpdateZone)
		api.DELETE("/users/:user_id/zones/:zone_id", h.DeleteZone)
		api.GET("/users/:user_id/zones/contains", h.QueryPoint)
	}

	srv := &http.Server{
		Addr:    opt.Addr,
		Handler: r,
	}

	return &Server{
		httpServer: srv,
		log:        l,
	}
}

func (s *Server) Start() error {
	s.log.Info("http server starting", slog.String("addr", s.httpServer.Addr))
	return s.httpServer.ListenAndServe()
}

func (s *Server) Shutdown() error {
	s.log.Info("http server shutdown requested")
	return s.httpServer.Close()
}
