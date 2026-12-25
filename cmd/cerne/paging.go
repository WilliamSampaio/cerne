package main

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

type pageRequest struct{ Limit, Offset int }

func parsePage(limit int, cursor string) (pageRequest, error) {
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 500 {
		return pageRequest{}, fmt.Errorf("invalid page limit")
	}
	if cursor == "" {
		return pageRequest{Limit: limit}, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || !strings.HasPrefix(string(raw), "v1:") {
		return pageRequest{}, fmt.Errorf("invalid cursor")
	}
	offset, err := strconv.Atoi(strings.TrimPrefix(string(raw), "v1:"))
	if err != nil || offset < 0 {
		return pageRequest{}, fmt.Errorf("invalid cursor")
	}
	return pageRequest{Limit: limit, Offset: offset}, nil
}

func pageSlice[T any](items []T, request pageRequest) ([]T, string) {
	if request.Offset >= len(items) {
		return []T{}, ""
	}
	end := request.Offset + request.Limit
	if end >= len(items) {
		return items[request.Offset:], ""
	}
	return items[request.Offset:end], base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("v1:%d", end)))
}
