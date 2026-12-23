package api

import (
	"net/http"

	"github.com/ozyshield/ozyshield-server/internal/knowledge"
)

// ListRunbooks returns the bounded catalog of operational runbooks available to authenticated users.
func (api *ServerAPI) ListRunbooks(w http.ResponseWriter, r *http.Request) {
	if api.Knowledge == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	writeJSON(w, http.StatusOK, api.Knowledge.List())
}

// GetRunbook returns one runbook by slug for authenticated users.
func (api *ServerAPI) GetRunbook(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if api.Knowledge == nil {
		writeAPIError(w, http.StatusNotFound, "runbook not found")
		return
	}
	doc, ok := api.Knowledge.Get(slug)
	if !ok {
		writeAPIError(w, http.StatusNotFound, "runbook not found")
		return
	}
	writeJSON(w, http.StatusOK, doc)
}

func (api *ServerAPI) chatReferences(query string) []string {
	if api.Knowledge == nil {
		return nil
	}
	docs := api.Knowledge.Search(query, 2)
	if len(docs) == 0 {
		return nil
	}
	refs := make([]string, 0, len(docs))
	for _, doc := range docs {
		refs = append(refs, knowledge.ReferenceSnippet(doc, 1400))
	}
	return refs
}
