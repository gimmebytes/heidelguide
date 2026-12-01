package handler

import "net/http"

// Route describes one HTTP route of the application.
type Route struct {
	Method      string
	Pattern     string
	Description string
	Handler     http.HandlerFunc
}

// Routes returns the application's route table. It is the single source for
// router registration in cmd/server and for the generated route reference in
// the docs (cmd/docgen).
func (h *Handler) Routes() []Route {
	return []Route{
		{http.MethodGet, "/", "Landing page listing all landmarks (highlighted first) with their average ratings", h.Landing},
		{http.MethodGet, "/landmarks/{id}", "Detail page for one landmark; unknown or non-numeric IDs render the 404 page", h.Detail},
		{http.MethodPost, "/landmarks/{id}/rating", "Stores the score (1-5) for the device in the X-Device-ID header and returns the updated rating widget fragment", h.SubmitRating},
		{http.MethodPost, "/language", "Sets the lang cookie (de or en) and redirects (303) to the Referer or /", h.SwitchLanguage},
		{http.MethodGet, "/docs", "Documentation index rendered from docs/README.md", h.DocsPage},
		{http.MethodGet, "/docs/{page}", "Documentation page rendered from docs/{page}.md; unknown pages render the 404 page", h.DocsPage},
		{http.MethodGet, "/static/*", "Serves files from the static/ directory", http.StripPrefix("/static", http.FileServer(http.Dir("static"))).ServeHTTP},
	}
}
