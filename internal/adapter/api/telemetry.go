package api

import (
	"context"
	"net/http"
	"strconv"

	"telemetry/internal/domain"
)

type inputRequest[In any] interface{ toInput() In }

func create[R inputRequest[In], In any](h *Handler, ingest func(context.Context, In) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req R
		if !decode(w, r, &req) {
			return
		}
		if err := ingest(r.Context(), req.toInput()); err != nil {
			h.writeError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, acceptedResponse{Status: "accepted"})
	}
}

func list[T, R any](h *Handler, query func(context.Context, domain.Filter) ([]T, error), toResponse func(T) R) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := parseFilter(r)
		if err != nil {
			h.writeError(w, err)
			return
		}
		items, err := query(r.Context(), filter)
		if err != nil {
			h.writeError(w, err)
			return
		}
		out := make([]R, 0, len(items))
		for _, it := range items {
			out = append(out, toResponse(it))
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func (h *Handler) getPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		h.writeError(w, &domain.ValidationError{Problems: []string{"id must be an integer"}})
		return
	}
	p, data, err := h.svc.GetPhotoContent(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.Header().Set("Content-Type", p.ContentType)
	_, _ = w.Write(data)
}
