package fazpi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testID = "11111111-1111-4111-8111-111111111111"

func fixtureClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	zero := 0
	c, err := NewClient(Options{APIKey: "fz_sk_" + strings.Repeat("a", 64), BaseURL: s.URL + "/v2/api/v1", MaxRetries: &zero})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func TestHTTPPrefixPaginationAndErrors(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v2/api/v1/conversations/"+testID+"/messages" || r.URL.Query().Get("after") != "9007199254740993" {
			t.Errorf("unexpected URL %s", r.URL)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer fz_sk_") {
			t.Error("missing key")
		}
		w.Header().Set("X-Request-ID", "req-safe")
		w.WriteHeader(409)
		fmt.Fprint(w, `{"error":{"code":"conflict","message":"Active run"}}`)
	})
	_, err := c.ListMessages(context.Background(), testID, MessageListParams{After: "9007199254740993", Limit: 2})
	var api *APIError
	if !errors.As(err, &api) || api.RequestID != "req-safe" || api.Status != 409 || calls != 1 {
		t.Fatalf("unexpected failure %v calls %d", err, calls)
	}
}
func TestWriteRetryIsIdempotent(t *testing.T) {
	var bodies, keys []string
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if len(keys) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(503)
			fmt.Fprint(w, `{}`)
			return
		}
		fmt.Fprint(w, `{"id":"`+testID+`"}`)
	})
	c.retries = 1
	_, err := c.CreateMessage(context.Background(), testID, CreateMessageParams{Text: "hello"}, RequestOptions{})
	if err != nil || len(keys) != 2 || keys[0] == "" || keys[0] != keys[1] || bodies[0] != bodies[1] {
		t.Fatalf("retry mismatch %v %v", keys, err)
	}
}
func TestRedirectNeverForwardsCredentials(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(302)
	})
	_, err := c.RetrieveRun(context.Background(), testID)
	var api *APIError
	if !errors.As(err, &api) || api.Status != 302 || calls != 1 {
		t.Fatalf("redirect followed: %v", err)
	}
}
func TestContextAndBoundedBodies(t *testing.T) {
	t.Run("deadline", func(t *testing.T) {
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		defer cancel()
		_, err := c.RetrieveRun(ctx, testID)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	})
	for _, body := range []string{"not json", string([]byte{255}), strings.Repeat("x", 9)} {
		t.Run("protocol", func(t *testing.T) {
			c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })
			c.limit = 8
			_, err := c.RetrieveRun(context.Background(), testID)
			var p *ProtocolError
			if !errors.As(err, &p) {
				t.Fatalf("expected protocol failure: %v", err)
			}
		})
	}
}
func streamFrame(id, kind, extra string) string {
	return fmt.Sprintf("id: %s\r\nevent: %s\r\ndata: {\"id\":%q,\"type\":%q,\"run_id\":%q,\"conversation_id\":%q%s}\r\n\r\n", id, kind, id, kind, testID, testID, extra)
}
func TestStreamResumeKeepsLargeCursorAndUTF8(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		if calls == 1 {
			fmt.Fprint(w, ": connected\r\n\r\n"+streamFrame("9007199254740993", "text.delta", `,"delta":"¡Buenos días!"`)+"id: 9007199254740994\ndata: {")
			return
		}
		if r.URL.Query().Get("after") != "9007199254740993" {
			t.Error("lost cursor")
		}
		fmt.Fprint(w, streamFrame("9007199254740993", "text.delta", `,"delta":"¡Buenos días!"`)+streamFrame("9007199254740994", "run.status", `,"run":{"status":"completed"}`))
	})
	s, err := c.StreamRun(context.Background(), testID, StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var events []PublicEvent
	for s.Next() {
		events = append(events, s.Event())
	}
	if s.Err() != nil || len(events) != 2 || calls != 2 || s.Cursor() != "9007199254740994" || events[0].Delta == nil || *events[0].Delta != "¡Buenos días!" {
		t.Fatalf("bad stream events=%v err=%v", events, s.Err())
	}
}
func TestStreamBoundsAndForeignRun(t *testing.T) {
	for _, body := range []string{strings.Repeat("x", 1024*1024+1), strings.ReplaceAll(streamFrame("1", "text.delta", ``), testID, "another")} {
		c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, body)
		})
		s, err := c.StreamRun(context.Background(), testID, StreamOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if s.Next() {
			t.Fatal("accepted malformed stream")
		}
		var p *ProtocolError
		if !errors.As(s.Err(), &p) {
			t.Fatal(s.Err())
		}
		s.Close()
	}
}

func TestFailedRunEventTerminatesWithoutReconnect(t *testing.T) {
	calls := 0
	c := fixtureClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, streamFrame("1", "run.error", `,"run":{"status":"failed","error":{"code":"execution_failed","message":"Failed","request_id":"safe"}}`))
	})
	stream, err := c.StreamRun(context.Background(), testID, StreamOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if !stream.Next() || stream.Event().Type != "run.error" {
		t.Fatal("missing terminal failure event")
	}
	if stream.Next() || stream.Err() != nil || calls != 1 {
		t.Fatalf("terminal failure reconnected: calls=%d err=%v", calls, stream.Err())
	}
}
