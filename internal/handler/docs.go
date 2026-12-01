package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// DocsPage handles GET /docs and GET /docs/{page} — renders one page of the
// project documentation from docs/; unknown pages render the 404 page.
func (h *Handler) DocsPage(w http.ResponseWriter, r *http.Request) {
	if h.Docs == nil {
		h.renderNotFound(w)
		return
	}
	page, ok := h.Docs.Page(chi.URLParam(r, "page"))
	if !ok {
		h.renderNotFound(w)
		return
	}

	locale := getLocale(r)
	data := PageData{
		Labels: h.Labels[locale],
		Locale: locale,
		Doc:    page,
		DocNav: h.Docs.Pages(),
	}

	tmpl, ok := h.Templates["docs.html"]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	if err := tmpl.ExecuteTemplate(w, "base.html", data); err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}
