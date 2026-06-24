package routes

import (
	"context"
	"net/http"
	"strings"
	"time"

	commentHandlers     "sf/src/internal/handlers/comment"
	featureListHandlers "sf/src/internal/handlers/feature_list"
	serviceHandlers     "sf/src/internal/handlers/service"
	summaryHandlers     "sf/src/internal/handlers/summary"
	versionHandlers     "sf/src/internal/handlers/summary_version"
	"sf/src/internal/logger"
	"sf/src/internal/utils"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

func NewRouter() http.Handler {
	r := chi.NewRouter()

	r.Use(utils.CORSMiddleware)
	r.Use(handlerLogger)
	r.Use(middleware.Recoverer)

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"healthy"}`))
	})

	r.Route("/services", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", serviceHandlers.ListHandler)
		r.Post("/", serviceHandlers.CreateHandler)
		r.Put("/{id}", serviceHandlers.UpdateHandler)
		r.Delete("/{id}", serviceHandlers.DeleteHandler)
	})

	r.Route("/summaries", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", summaryHandlers.GetHandler)
		r.Post("/generate", summaryHandlers.GenerateHandler)
		r.Post("/{id}/approve", summaryHandlers.ApproveHandler)
	})

	r.Route("/summary-comments", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", commentHandlers.ListHandler)
		r.Post("/", commentHandlers.AddHandler)
	})

	r.Route("/summary-versions", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", versionHandlers.ListHandler)
	})

	r.Route("/feature-lists", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", featureListHandlers.GetHandler)
		r.Post("/generate", featureListHandlers.GenerateHandler)
		r.Post("/{id}/approve", featureListHandlers.ApproveHandler)
	})

	r.Route("/feature-list-versions", func(r chi.Router) {
		r.Use(jwtMiddleware)
		r.Get("/", featureListHandlers.ListVersionsHandler)
	})

	return r
}

func jwtMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		var rawToken string
		if authHeader != "" {
			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
				utils.WriteError(w, http.StatusUnauthorized, "Authorization header must be Bearer <token>")
				return
			}
			rawToken = parts[1]
		} else {
			rawToken = r.URL.Query().Get("token")
		}
		if rawToken == "" {
			utils.WriteError(w, http.StatusUnauthorized, "Authorization required")
			return
		}
		claims, err := utils.VerifyToken(rawToken)
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}
		ctx := context.WithValue(r.Context(), "user_id", claims.UserID)
		ctx = context.WithValue(ctx, "email", claims.Email)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func handlerLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		logger.LogHandler("%s %s from %s - %d %dB in %s",
			r.Method, r.URL.Path, r.RemoteAddr,
			ww.Status(), ww.BytesWritten(), time.Since(start))
	})
}
