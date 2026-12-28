package worldadmin

import "net/http"

// newsRoutes serves the News tab (Phase 176): list/add/delete
// website news posts through seams into the website news store.
func (h *handler) newsRoutes(w http.ResponseWriter, r *http.Request) error {
	if h.seams.NewsList == nil {
		return &httpError{404, "News posting is not wired"}
	}
	switch r.Method {
	case http.MethodGet:
		posts, err := h.seams.NewsList()
		if err != nil {
			return err
		}
		if posts == nil {
			posts = []any{}
		}
		sendJSON(w, 200, map[string]any{"posts": posts})
		return nil
	case http.MethodPost:
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if h.seams.NewsAdd == nil {
			return &httpError{404, "News posting is not wired"}
		}
		body, err := readJSON(r)
		if err != nil {
			return err
		}
		title, _ := body["title"].(string)
		text, _ := body["body"].(string)
		author, _ := body["author"].(string)
		post, err := h.seams.NewsAdd(title, text, author)
		if err != nil {
			return &httpError{400, err.Error()}
		}
		h.logger.Printf("[world-admin] news post added: %q", title)
		sendJSON(w, 201, post)
		return nil
	case http.MethodDelete:
		if !originAllowed(r) {
			return &httpError{403, "Cross-origin request refused"}
		}
		if h.seams.NewsDelete == nil {
			return &httpError{404, "News posting is not wired"}
		}
		id := r.URL.Query().Get("id")
		if err := h.seams.NewsDelete(id); err != nil {
			return &httpError{400, err.Error()}
		}
		sendJSON(w, 200, map[string]any{"deleted": true})
		return nil
	default:
		return methodNotAllowed()
	}
}
