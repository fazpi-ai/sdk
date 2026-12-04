package fazpi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestDownloadBinaryAndAuthorizationErrors(t *testing.T) {
	pdf := append([]byte("%PDF-1.7\n"), 0xff, 0x00, 0x80)
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v2/api/v1/conversations/"+testID+"/files/"+testID || r.Header.Get("Accept") != "application/octet-stream" {
			t.Error("incorrect download route")
		}
		if calls == 1 {
			w.Header().Set("Content-Type", "application/pdf")
			w.Write(pdf)
		} else {
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"code":"not_found","message":"Not available"}}`)
		}
	})
	got, err := c.DownloadFile(context.Background(), testID, testID)
	if err != nil || !bytes.Equal(got, pdf) {
		t.Fatalf("binary changed: %v", err)
	}
	_, err = c.DownloadFile(context.Background(), testID, testID)
	var api *APIError
	if !errors.As(err, &api) || api.Status != 404 {
		t.Fatalf("download error: %v", err)
	}
	if _, err = c.DownloadFile(context.Background(), testID, "../file"); err == nil {
		t.Fatal("invalid ID accepted")
	}
}
func TestDownloadBound(t *testing.T) {
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, (20<<20)+1)) })
	if _, err := c.DownloadFile(context.Background(), testID, testID); err == nil {
		t.Fatal("oversized output accepted")
	}
}
