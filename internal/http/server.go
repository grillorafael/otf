package http

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/felixge/httpsnoop"
	gorillaHandlers "github.com/gorilla/handlers"
	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/leg100/otf/internal"
	"github.com/leg100/otf/internal/json"
	"github.com/leg100/otf/internal/logr"
	"github.com/leg100/otf/internal/path"
	"github.com/leg100/otf/internal/ui/static"
)

const (
	APIBasePath = "/otfapi"
	DefaultURL  = "https://localhost:8080"

	// shutdownTimeout is the time given for outstanding requests to finish
	// before shutdown.
	shutdownTimeout = 1 * time.Second
	// readHeaderTimeout is the time given to a client to send request headers,
	// which prevents slow clients from tying up connections. There are
	// deliberately no timeouts for reading the body or writing the response,
	// because there are endpoints for large uploads, long polling, and event
	// streams.
	readHeaderTimeout     = 30 * time.Second
	headersKey        key = "headers"
)

var versionPayload = json.MustMarshal(struct {
	Version string
	Commit  string
	Built   string
}{
	Version: internal.Version,
	Commit:  internal.Commit,
	Built:   internal.Built,
})

type (
	// ServerConfig is the http server config
	ServerConfig struct {
		SSL                  bool
		CertFile, KeyFile    string
		EnableRequestLogging bool

		Handlers []internal.Handlers
		// middleware to intercept requests, executed in the order given.
		Middleware []mux.MiddlewareFunc
	}

	// Server is the http server for OTF
	Server struct {
		logr.Logger
		ServerConfig

		server *http.Server
	}

	// unexported type for use with embedding values in contexts
	key string
)

// NewServer constructs the http server for OTF
func NewServer(logger logr.Logger, cfg ServerConfig) (*Server, error) {
	if cfg.SSL {
		if cfg.CertFile == "" || cfg.KeyFile == "" {
			return nil, fmt.Errorf("must provide both --cert-file and --key-file")
		}
	}

	r := mux.NewRouter()

	// Catch panics and return 500s
	r.Use(gorillaHandlers.RecoveryHandler(gorillaHandlers.PrintRecoveryStack(true)))

	// Add headers instructing browsers to enable additional protections
	r.Use(securityHeaders)

	// Serve static files
	if err := static.AddHandler(logger, r); err != nil {
		return nil, err
	}

	// Prometheus metrics
	r.HandleFunc("/metrics", promhttp.Handler().ServeHTTP)

	r.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-type", "application/json")
		w.Write(versionPayload)
	})

	// Subrouter for service routes
	svcRouter := r.NewRoute().Subrouter()

	// this middleware adds http headers from the request to the context
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), headersKey, r.Header)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})

	// Subject service routes to provided middleware, verifying tokens,
	// sessions.
	svcRouter.Use(cfg.Middleware...)

	// Add handlers for each service
	for _, h := range cfg.Handlers {
		h.AddHandlers(svcRouter)
	}

	// Optionally log every request
	if cfg.EnableRequestLogging {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				m := httpsnoop.CaptureMetrics(next, w, r)
				logger.Info("request",
					"duration", fmt.Sprintf("%dms", m.Duration.Milliseconds()),
					"status", m.Code,
					"method", r.Method,
					"path", fmt.Sprintf("%s?%s", r.URL.Path, r.URL.RawQuery))
			})
		})
	}

	// Apply caching to UI responses
	//
	// TODO: consider applying to all responses, including API.
	r.Use((&etagMiddleware{
		logger: logger,
		prefix: path.Prefix,
	}).middleware)

	return &Server{
		Logger:       logger,
		ServerConfig: cfg,
		server:       &http.Server{Handler: r, ReadHeaderTimeout: readHeaderTimeout},
	}, nil
}

// securityHeaders is middleware that adds response headers instructing browsers
// to enable additional protections.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Prevent other sites from embedding pages in a frame and tricking users
		// into clicking on something, e.g. consenting to a terraform login.
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		// Prevent browsers from guessing the content type, e.g. interpreting
		// logs as HTML.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

// Start starts serving http traffic on the given listener and waits until the server exits due to
// error or the context is cancelled.
func (s *Server) Start(ctx context.Context, ln net.Listener) (err error) {
	errch := make(chan error)

	go func() {
		if s.SSL {
			errch <- s.server.ServeTLS(ln, s.CertFile, s.KeyFile)
		} else {
			errch <- s.server.Serve(ln)
		}
	}()

	s.Info("started server", "address", ln.Addr().String(), "ssl", s.SSL)

	// Block until server stops listening or context is cancelled.
	select {
	case err := <-errch:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-ctx.Done():
		s.Info("gracefully shutting down server...")

		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := s.server.Shutdown(ctx); err != nil {
			return s.server.Close()
		}

		return nil
	}
}

func HeadersFromContext(ctx context.Context) (http.Header, error) {
	headers, ok := ctx.Value(headersKey).(http.Header)
	if !ok {
		return nil, errors.New("no http headers found in context")
	}
	return headers, nil
}
