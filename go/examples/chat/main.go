// Backend-only chat example. Keep the API key on your server.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	fazpi "github.com/fazpi-ai/sdk/go"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client, err := fazpi.NewClient(fazpi.Options{APIKey: os.Getenv("FAZPI_API_KEY"), BaseURL: os.Getenv("FAZPI_BASE_URL"), Timeout: 2 * time.Minute})
	if err != nil {
		log.Fatal(err)
	}
	var conversation fazpi.Conversation
	if id := os.Getenv("FAZPI_CONVERSATION_ID"); id != "" {
		conversation, err = client.RetrieveConversation(ctx, id)
	} else {
		kind := os.Getenv("FAZPI_TARGET_TYPE")
		if kind == "" {
			kind = "agent"
		}
		subject := os.Getenv("FAZPI_SUBJECT_ID")
		if subject == "" {
			subject = "demo-backend-user"
		}
		conversation, err = client.CreateConversation(ctx, fazpi.CreateConversationParams{SubjectID: subject, Target: fazpi.Target{Type: kind, ID: os.Getenv("FAZPI_TARGET_ID")}}, fazpi.RequestOptions{})
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("conversation_id:", conversation.ID)
	text := os.Getenv("FAZPI_TEXT")
	if text == "" {
		text = "¿Qué hora es?"
	}
	run, err := client.CreateMessage(ctx, conversation.ID, fazpi.CreateMessageParams{Text: text}, fazpi.RequestOptions{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("run_id:", run.ID)
	stream, err := client.StreamRun(ctx, run.ID, fazpi.StreamOptions{})
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()
	for stream.Next() {
		event := stream.Event()
		switch event.Type {
		case "activity":
			fmt.Printf("activity: %+v\n", event.Activity)
		case "text.delta":
			if event.Delta != nil {
				fmt.Print(*event.Delta)
			}
		case "run.status":
			fmt.Printf("\nstatus: %s\n", event.Run.Status)
		}
	}
	if err = stream.Err(); err != nil {
		log.Fatal(err)
	}
	history, err := client.ListMessages(ctx, conversation.ID, fazpi.MessageListParams{})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("\nhistory: %+v\n", history)
}
