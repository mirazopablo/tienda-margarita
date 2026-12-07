package handler

import (
	"net/http"
	"strconv"
)

const (
	defaultPageLimit = 20
	maxPageLimit     = 100
)

// PaginatedResponse is the standard envelope for paginated admin collections.
type PaginatedResponse[T any] struct {
	Items      []T      `json:"items"`
	Total      int      `json:"total"`
	Page       int      `json:"page"`
	Limit      int      `json:"limit"`
	HasMore    bool     `json:"has_more"`
	DeletedIDs []string `json:"deleted_ids,omitempty"`
	ServerTime string   `json:"server_time,omitempty"`
}

// ParsePagination extracts page, limit, and SQL offset from query parameters.
func ParsePagination(r *http.Request) (page, limit, offset int) {
	page = 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			page = parsed
		}
	}

	limit = defaultPageLimit
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}

	offset = (page - 1) * limit
	return page, limit, offset
}

// NewPaginatedResponse builds a PaginatedResponse and computes has_more.
func NewPaginatedResponse[T any](items []T, total, page, limit int) PaginatedResponse[T] {
	if items == nil {
		items = []T{}
	}
	return PaginatedResponse[T]{
		Items:   items,
		Total:   total,
		Page:    page,
		Limit:   limit,
		HasMore: (page * limit) < total,
	}
}

