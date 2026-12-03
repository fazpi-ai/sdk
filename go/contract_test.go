package fazpi

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestPublicModelsMatchContract(t *testing.T) {
	raw, err := os.ReadFile("../openapi.json")
	if os.IsNotExist(err) {
		t.Skip("OpenAPI contract is verified from the repository checkout; it is outside the standalone Go module")
	}
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err = json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	cases := map[string]any{"Conversation": Conversation{}, "Message": Message{}, "Run": Run{}, "MessagePage": MessagePage{Data: []Message{}}, "PublicEvent": PublicEvent{ID: "9007199254740993", Type: "run.status"}, "CreateConversation": CreateConversationParams{}, "CreateMessage": CreateMessageParams{}, "APIError": APIErrorBody{}}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			data, e := json.Marshal(value)
			if e != nil {
				t.Fatal(e)
			}
			var fields map[string]json.RawMessage
			if e = json.Unmarshal(data, &fields); e != nil {
				t.Fatal(e)
			}
			spec, ok := contract.Components.Schemas[name]
			if !ok {
				t.Fatal("missing schema")
			}
			for field := range fields {
				if _, ok := spec.Properties[field]; !ok {
					t.Fatalf("undocumented public field %s", field)
				}
			}
			for _, field := range spec.Required {
				if _, ok := fields[field]; !ok {
					t.Fatalf("missing required field %s", field)
				}
			}
		})
	}
}
func TestCursorPrecisionAndNullableAgent(t *testing.T) {
	var event PublicEvent
	if err := json.Unmarshal([]byte(`{"id":"9007199254740993","type":"message.completed","conversation_id":"conversation","run_id":"run","message":{"id":"message","conversation_id":"conversation","role":"user","text":"Hola","agent":null,"created_at":"2026-12-02T00:00:00Z"}}`), &event); err != nil {
		t.Fatal(err)
	}
	if event.ID != "9007199254740993" || event.Message.Agent != nil || !event.Message.CreatedAt.Equal(time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("public JSON representation changed")
	}
}
