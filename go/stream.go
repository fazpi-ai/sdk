package fazpi

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

type StreamOptions struct {
	After         string
	MaxReconnects *int
}

// Stream holds one observer connection. Close releases it; it never cancels the run.
// Next, Event and Err follow the conventional Go iterator pattern. Not concurrent-safe.
type Stream struct {
	client    *Client
	ctx       context.Context
	runID     string
	after     string
	remaining int
	response  *http.Response
	cancel    context.CancelFunc
	reader    *bufio.Reader
	event     PublicEvent
	err       error
	terminal  bool
	closed    bool
	skipLF    bool
}

func parseCursor(value string) (int64, error) {
	if value == "" {
		return 0, &ProtocolError{"invalid stream cursor"}
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return 0, &ProtocolError{"invalid stream cursor"}
		}
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, &ProtocolError{"invalid stream cursor"}
	}
	return n, nil
}
func (c *Client) StreamRun(ctx context.Context, id string, o StreamOptions) (*Stream, error) {
	if err := validID(id); err != nil {
		return nil, err
	}
	after := o.After
	if after == "" {
		after = "0"
	}
	if _, err := parseCursor(after); err != nil {
		return nil, err
	}
	retries := 2
	if o.MaxReconnects != nil {
		retries = *o.MaxReconnects
	}
	if retries < 0 || retries > 5 {
		return nil, errors.New("invalid reconnect limit")
	}
	s := &Stream{client: c, ctx: ctx, runID: id, after: after, remaining: retries}
	if err := s.connect(); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Stream) connect() error {
	res, cancel, err := s.client.request(s.ctx, "GET", "/runs/"+s.runID+"/events", url.Values{"after": {s.after}}, nil, "", nil, true)
	if err != nil {
		return err
	}
	s.response = res
	s.cancel = cancel
	s.reader = bufio.NewReaderSize(res.Body, 4096)
	s.skipLF = false
	return nil
}
func (s *Stream) disconnect() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.response != nil {
		s.response.Body.Close()
		s.response = nil
	}
	s.reader = nil
}
func (s *Stream) Close() error       { s.closed = true; s.disconnect(); return nil }
func (s *Stream) Event() PublicEvent { return s.event }
func (s *Stream) Err() error         { return s.err }

// Cursor returns the last fully delivered event ID; persist it to resume later.
func (s *Stream) Cursor() string { return s.after }
func (s *Stream) readLine() (string, error) {
	var line []byte
	for {
		b, err := s.reader.ReadByte()
		if err != nil {
			return "", err
		}
		if s.skipLF {
			s.skipLF = false
			if b == '\n' {
				continue
			}
		}
		if b == '\r' {
			s.skipLF = true
			break
		}
		if b == '\n' {
			break
		}
		line = append(line, b)
		if len(line) > 1024*1024 {
			return "", &ProtocolError{"SSE line exceeds 1 MiB"}
		}
	}
	if !utf8.Valid(line) {
		return "", &ProtocolError{"invalid UTF-8 stream"}
	}
	return string(line), nil
}
func (s *Stream) readEvent() (PublicEvent, error) {
	var data []string
	var id, kind string
	size := 0
	for {
		line, err := s.readLine()
		if err != nil {
			return PublicEvent{}, err
		}
		size += len(line) + 1
		if size > 1024*1024 {
			return PublicEvent{}, &ProtocolError{"SSE frame exceeds 1 MiB"}
		}
		if line == "" {
			if len(data) == 0 {
				size = 0
				id = ""
				kind = ""
				continue
			}
			var event PublicEvent
			if err = json.Unmarshal([]byte(strings.Join(data, "\n")), &event); err != nil {
				return event, &ProtocolError{"invalid SSE JSON"}
			}
			if event.ID == "" || event.ID != id || event.Type != kind || event.RunID != s.runID || event.ConversationID == "" {
				return event, &ProtocolError{"invalid SSE event envelope"}
			}
			if _, err = parseCursor(id); err != nil {
				return event, err
			}
			return event, nil
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		value := ""
		if len(parts) == 2 {
			value = strings.TrimPrefix(parts[1], " ")
		}
		switch parts[0] {
		case "data":
			data = append(data, value)
		case "id":
			id = value
		case "event":
			kind = value
		}
	}
}
func (s *Stream) Next() bool {
	if s.closed || s.err != nil {
		return false
	}
	if s.terminal {
		s.Close()
		return false
	}
	for {
		event, err := s.readEvent()
		if err == nil {
			current, _ := parseCursor(event.ID)
			previous, _ := parseCursor(s.after)
			if current <= previous {
				continue
			}
			s.after = event.ID
			s.event = event
			if (event.Type == "run.status" || event.Type == "run.error") && event.Run != nil {
				switch event.Run.Status {
				case RunCompleted, RunFailed, RunCancelled:
					s.terminal = true
					s.disconnect()
				}
			}
			return true
		}
		s.disconnect()
		var protocol *ProtocolError
		if s.ctx.Err() != nil {
			s.err = s.ctx.Err()
			return false
		}
		if errors.As(err, &protocol) {
			s.err = err
			return false
		}
		if s.remaining == 0 {
			if errors.Is(err, io.EOF) {
				s.err = &TransportError{errors.New("stream ended before terminal run status")}
			} else {
				s.err = &TransportError{err}
			}
			return false
		}
		s.remaining--
		if err = s.connect(); err != nil {
			s.err = err
			return false
		}
	}
}
