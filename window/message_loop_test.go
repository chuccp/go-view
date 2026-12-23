package window

import (
	"testing"
	"time"
)

func TestMessageLoopCoalescesTopicsWithoutBlockingSender(t *testing.T) {
	loop := newMessageLoop()
	defer loop.Close()

	start := time.Now()
	for index := 0; index < 10000; index++ {
		if !loop.Send("progress", index) {
			t.Fatal("send failed before close")
		}
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("10000 non-blocking sends took %v", elapsed)
	}
	loop.Send("trace", "latest trace")

	received := make(chan WindowMessage, 2)
	loop.SetHandler(func(message WindowMessage) {
		received <- message
	})

	messages := make(map[string]WindowMessage)
	for len(messages) < 2 {
		select {
		case message := <-received:
			messages[message.Topic] = message
		case <-time.After(2 * time.Second):
			t.Fatalf("messages were not consumed: %+v", messages)
		}
	}
	if messages["progress"].Payload != 9999 {
		t.Fatalf("progress payload = %v", messages["progress"].Payload)
	}
	if messages["trace"].Payload != "latest trace" {
		t.Fatalf("trace payload = %v", messages["trace"].Payload)
	}
}

func TestMessageLoopCloseStopsSend(t *testing.T) {
	loop := newMessageLoop()
	loop.Close()
	if loop.Send("closed", 1) {
		t.Fatal("send succeeded after close")
	}
}
