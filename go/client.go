package fazpi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Options configures a backend client. Keys must never be sent to a browser.
type Options struct {
	APIKey            string
	BaseURL           string
	HTTPClient        *http.Client
	Timeout           time.Duration
	MaxRetries        *int // nil defaults to 2; pointer to zero disables retries.
	MaxResponseBytes  int64
	AllowInsecureHTTP bool
}
type RequestOptions struct{ IdempotencyKey string }
type MessageListParams struct {
	After string
	Limit int
}
type APIError struct {
	Status     int
	Code       string
	Message    string
	RequestID  string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	return fmt.Sprintf("Fazpi HTTP %d (%s): %s", e.Status, e.Code, e.Message)
}

type ProtocolError struct{ Message string }

func (e *ProtocolError) Error() string { return e.Message }

type TransportError struct{ Err error }

func (e *TransportError) Error() string { return "Fazpi network request failed" }
func (e *TransportError) Unwrap() error { return e.Err }

type Client struct {
	base    *url.URL
	key     string
	http    *http.Client
	timeout time.Duration
	retries int
	limit   int64
}

var keyPattern = regexp.MustCompile(`^fz_sk_[0-9a-f]{64}$`)
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func NewClient(o Options) (*Client, error) {
	if !keyPattern.MatchString(o.APIKey) {
		return nil, errors.New("valid server API key required")
	}
	u, err := url.Parse(o.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid base URL")
	}
	host := u.Hostname()
	if u.Scheme == "http" && host != "localhost" && host != "127.0.0.1" && host != "::1" && !o.AllowInsecureHTTP {
		return nil, errors.New("HTTPS required")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	timeout := o.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if timeout < 0 {
		return nil, errors.New("invalid timeout")
	}
	retries := 2
	if o.MaxRetries != nil {
		retries = *o.MaxRetries
	}
	if retries < 0 || retries > 5 {
		return nil, errors.New("invalid retry limit")
	}
	limit := o.MaxResponseBytes
	if limit == 0 {
		limit = 8 * 1024 * 1024
	}
	if limit < 1 || limit > 64*1024*1024 {
		return nil, errors.New("invalid response size limit")
	}
	h := http.DefaultClient
	if o.HTTPClient != nil {
		h = o.HTTPClient
	}
	copyClient := *h
	copyClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{u, o.APIKey, &copyClient, timeout, retries, limit}, nil
}
func operationKey(o RequestOptions) (string, error) {
	if o.IdempotencyKey != "" {
		if len(o.IdempotencyKey) > 128 {
			return "", errors.New("invalid idempotency key")
		}
		for _, c := range o.IdempotencyKey {
			if c < 33 || c > 126 {
				return "", errors.New("invalid idempotency key")
			}
		}
		return o.IdempotencyKey, nil
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
func validID(id string) error {
	if !idPattern.MatchString(id) {
		return errors.New("invalid resource ID")
	}
	return nil
}
func retryStatus(status int) bool {
	switch status {
	case 408, 429, 500, 502, 503, 504:
		return true
	}
	return false
}
func retryDelay(value string, attempt int) time.Duration {
	if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds >= 0 {
		if seconds > 30 {
			seconds = 30
		}
		return time.Duration(seconds * float64(time.Second))
	}
	if stamp, err := http.ParseTime(value); err == nil {
		d := time.Until(stamp)
		if d < 0 {
			return 0
		}
		if d > 30*time.Second {
			return 30 * time.Second
		}
		return d
	}
	return time.Duration(200*(1<<attempt)) * time.Millisecond
}
func (c *Client) request(ctx context.Context, method, path string, query url.Values, body any, key string, out any, stream bool) (*http.Response, context.CancelFunc, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	keep := false
	defer func() {
		if !keep {
			cancel()
		}
	}()
	var encoded []byte
	var err error
	if body != nil {
		encoded, err = json.Marshal(body)
		if err != nil {
			return nil, nil, err
		}
	}
	u := *c.base
	u.Path += path
	u.RawQuery = query.Encode()
	for attempt := 0; ; attempt++ {
		req, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(encoded))
		if e != nil {
			return nil, nil, e
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Accept", "application/json")
		if _, binary := out.(*downloadBytes); binary {
			req.Header.Set("Accept", "application/octet-stream")
		}
		req.Header.Set("X-Fazpi-SDK", "go/0.3.0")
		if stream {
			req.Header.Set("Accept", "text/event-stream")
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		res, e := c.http.Do(req)
		var failure error
		delay := retryDelay("", attempt)
		transient := false
		if e != nil {
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			failure = &TransportError{e}
			transient = true
		} else {
			if stream && res.StatusCode >= 200 && res.StatusCode < 300 {
				if !strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/event-stream") {
					res.Body.Close()
					return nil, nil, &ProtocolError{"expected text/event-stream"}
				}
				keep = true
				return res, cancel, nil
			}
			limit := c.limit
			_, binary := out.(*downloadBytes)
			if binary && res.StatusCode >= 200 && res.StatusCode < 300 {
				limit = 20 << 20
			}
			raw, readErr := io.ReadAll(io.LimitReader(res.Body, limit+1))
			res.Body.Close()
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if readErr != nil {
				failure = &TransportError{readErr}
				transient = true
			} else if int64(len(raw)) > limit {
				return nil, nil, &ProtocolError{"response exceeds configured size limit"}
			} else if !utf8.Valid(raw) && !(binary && res.StatusCode >= 200 && res.StatusCode < 300) {
				return nil, nil, &ProtocolError{"invalid UTF-8 response"}
			} else if res.StatusCode < 200 || res.StatusCode >= 300 {
				var envelope struct {
					Error APIErrorBody `json:"error"`
				}
				_ = json.Unmarshal(raw, &envelope)
				detail := envelope.Error
				if detail.Code == "" {
					detail.Code = "http_error"
				}
				if detail.Message == "" {
					detail.Message = http.StatusText(res.StatusCode)
				}
				if id := res.Header.Get("X-Request-ID"); id != "" {
					detail.RequestID = id
				}
				delay = retryDelay(res.Header.Get("Retry-After"), attempt)
				failure = &APIError{res.StatusCode, detail.Code, detail.Message, detail.RequestID, delay}
				transient = retryStatus(res.StatusCode)
			} else {
				if target, ok := out.(*downloadBytes); ok {
					*target = raw
					return nil, nil, nil
				}
				if e = json.Unmarshal(raw, out); e != nil {
					return nil, nil, &ProtocolError{"invalid JSON response"}
				}
				return nil, nil, nil
			}
		}
		safe := method == http.MethodGet || key != "" || strings.HasSuffix(path, "/cancel")
		if !safe || !transient || attempt >= c.retries {
			return nil, nil, failure
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil, ctx.Err()
		case <-timer.C:
		}
	}
}
func (c *Client) CreateConversation(ctx context.Context, p CreateConversationParams, o RequestOptions) (Conversation, error) {
	var result Conversation
	key, err := operationKey(o)
	if err != nil {
		return result, err
	}
	_, _, err = c.request(ctx, "POST", "/conversations", nil, p, key, &result, false)
	return result, err
}
func (c *Client) RetrieveConversation(ctx context.Context, id string) (Conversation, error) {
	var result Conversation
	if err := validID(id); err != nil {
		return result, err
	}
	_, _, err := c.request(ctx, "GET", "/conversations/"+id, nil, nil, "", &result, false)
	return result, err
}
func (c *Client) CreateMessage(ctx context.Context, id string, p CreateMessageParams, o RequestOptions) (Run, error) {
	var result Run
	if err := validID(id); err != nil {
		return result, err
	}
	key, err := operationKey(o)
	if err != nil {
		return result, err
	}
	_, _, err = c.request(ctx, "POST", "/conversations/"+id+"/messages", nil, p, key, &result, false)
	return result, err
}
func (c *Client) ListMessages(ctx context.Context, id string, p MessageListParams) (MessagePage, error) {
	var result MessagePage
	if err := validID(id); err != nil {
		return result, err
	}
	q := url.Values{}
	if p.After != "" {
		q.Set("after", p.After)
	}
	if p.Limit != 0 {
		q.Set("limit", strconv.Itoa(p.Limit))
	}
	_, _, err := c.request(ctx, "GET", "/conversations/"+id+"/messages", q, nil, "", &result, false)
	return result, err
}
func (c *Client) RetrieveRun(ctx context.Context, id string) (Run, error) {
	var result Run
	if err := validID(id); err != nil {
		return result, err
	}
	_, _, err := c.request(ctx, "GET", "/runs/"+id, nil, nil, "", &result, false)
	return result, err
}
func (c *Client) CancelRun(ctx context.Context, id string) (Run, error) {
	var result Run
	if err := validID(id); err != nil {
		return result, err
	}
	_, _, err := c.request(ctx, "POST", "/runs/"+id+"/cancel", nil, nil, "", &result, false)
	return result, err
}

type downloadBytes []byte

// DownloadFile returns up to 20 MiB of an assistant-published file. Both IDs are
// checked by the API against the live application's conversation grants.
func (c *Client) DownloadFile(ctx context.Context, conversationID, fileID string) ([]byte, error) {
	if err := validID(conversationID); err != nil {
		return nil, err
	}
	if err := validID(fileID); err != nil {
		return nil, err
	}
	var out downloadBytes
	_, _, err := c.request(ctx, "GET", "/conversations/"+conversationID+"/files/"+fileID, nil, nil, "", &out, false)
	return []byte(out), err
}
