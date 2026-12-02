package common

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONBodyLimit(t *testing.T) {
	for _, size := range []int{MaxJSONBodyBytes, MaxJSONBodyBytes + 1} {
		body := "{}" + strings.Repeat(" ", size-2)
		req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
		rec := httptest.NewRecorder()
		var value map[string]interface{}
		err := DecodeJSONBody(rec, req, &value)
		if size == MaxJSONBodyBytes {
			if err != nil || value == nil {
				t.Fatalf("body within limit: value=%v err=%v", value, err)
			}
			continue
		}
		if err == nil {
			t.Fatal("accepted body beyond limit")
		}
		WriteError(rec, err)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d, want 413", rec.Code)
		}
	}
}
