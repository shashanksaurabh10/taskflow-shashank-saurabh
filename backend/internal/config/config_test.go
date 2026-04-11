package config

import "testing"

func TestParsePaginationDefaults(t *testing.T) {
	_, limit, offset := ParsePagination("", "")
	if limit != 20 || offset != 0 {
		t.Fatalf("defaults: limit=%d offset=%d", limit, offset)
	}
}
