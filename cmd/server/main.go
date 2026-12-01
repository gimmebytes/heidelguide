package main

import (
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/go-chi/chi/v5"
	"github.com/heidelguide/heidelguide/internal/docs"
	"github.com/heidelguide/heidelguide/internal/handler"
	"github.com/heidelguide/heidelguide/internal/i18n"
	"github.com/heidelguide/heidelguide/internal/middleware"
	"github.com/heidelguide/heidelguide/internal/store"
)

func main() {
	// Set up structured logger.
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Open SQLite store.
	s, err := store.Open("heidelberg.db")
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer s.Close()
	slog.Info("database opened", "path", "heidelberg.db")

	// Run migrations and seed data.
	if err := s.Bootstrap(); err != nil {
		slog.Error("failed to bootstrap database", "error", err)
		os.Exit(1)
	}
	slog.Info("database ready")

	// Define template functions.
	funcMap := template.FuncMap{
		"categoryColorClass": handler.CategoryColorClass,
		"seq":                handler.Seq,
		"ratingFor":          handler.RatingFor,
	}

	// Parse templates - each page template is combined with base.html.
	templates := make(map[string]*template.Template)
	baseFile := filepath.Join("templates", "base.html")
	ratingWidget := filepath.Join("templates", "partials", "rating_widget.html")

	pages := []string{"landing.html", "detail.html", "404.html", "docs.html"}
	for _, page := range pages {
		pageFile := filepath.Join("templates", page)
		parseFiles := []string{baseFile, pageFile}
		// Include partials for pages that need them.
		if page == "detail.html" {
			parseFiles = append(parseFiles, ratingWidget)
		}
		t, err := template.New(page).Funcs(funcMap).ParseFiles(parseFiles...)
		if err != nil {
			slog.Error("failed to parse template", "file", page, "error", err)
			os.Exit(1)
		}
		templates[page] = t
	}

	// Also parse rating widget as standalone template for HTMX partial responses.
	ratingTmpl, err := template.New("rating_widget.html").Funcs(funcMap).ParseFiles(ratingWidget)
	if err != nil {
		slog.Error("failed to parse rating widget template", "error", err)
		os.Exit(1)
	}
	templates["rating_widget.html"] = ratingTmpl

	// Load and render the documentation pages from docs/.
	site, err := docs.Load("docs")
	if err != nil {
		slog.Error("failed to load docs", "error", err)
		os.Exit(1)
	}

	// Create handler with dependencies.
	h := handler.New(s, templates, i18n.Labels(), site)

	// Create chi router and register routes.
	r := chi.NewRouter()

	// Wire request logging middleware.
	r.Use(middleware.RequestLogger)

	for _, rt := range h.Routes() {
		r.Method(rt.Method, rt.Pattern, rt.Handler)
	}

	// Determine port.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	addr := ":" + port
	slog.Info("server listening", "addr", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}
