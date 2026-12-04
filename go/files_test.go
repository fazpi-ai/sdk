package fazpi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func TestSendPDFWithRetry(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		var in CreateMessageParams
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if in.Text != "" || len(in.Files) != 1 || string(in.Files[0].Content) != "%PDF-1.7\nfixture" || r.Header.Get("Idempotency-Key") != "pdf-key" {
			t.Errorf("bad PDF request: %+v", in)
		}
		if calls == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(503)
			fmt.Fprint(w, `{}`)
			return
		}
		fmt.Fprint(w, `{"id":"`+testID+`"}`)
	})
	c.retries = 1
	_, err := c.CreateMessage(context.Background(), testID, CreateMessageParams{Files: []InputFile{{Name: "documento.pdf", Content: []byte("%PDF-1.7\nfixture")}}}, RequestOptions{IdempotencyKey: "pdf-key"})
	if err != nil || calls != 2 {
		t.Fatalf("PDF send: %v calls=%d", err, calls)
	}
}
