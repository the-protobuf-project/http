package transcode_test

import (
	"sync"
	"testing"
	"time"

	"github.com/the-protobuf-project/http/transcode-go"
)

func TestChannelsTakeTurnsOnTheSharedQueue(t *testing.T) {
	const messages = 60
	payload := []byte(repeat(60 << 10))
	var start sync.WaitGroup
	start.Add(1)
	srv := newChannelServer(t, full{funcs{stream: func(_ *transcode.Call, s *transcode.Stream) error {
		start.Wait()
		for i := 0; i < messages; i++ {
			if err := s.Send(payload); err != nil {
				return err
			}
		}
		return nil
	}}}, transcode.WebSocketOptions{PingInterval: -1, IdleTimeout: -1, SendQueue: 2})
	c := srv.channels(t)
	c.open(1, "/v1/watch", `"credit":1000`)
	c.open(2, "/v1/watch", `"credit":1000`)
	start.Done()
	time.Sleep(300 * time.Millisecond) // The client reads nothing: the queue fills and both wait.

	var order []int
	for len(order) < 2*messages {
		d := c.next()
		if d.Message != nil {
			order = append(order, d.Channel)
		}
	}
	// Neither channel may finish while the other has hardly started: they take
	// turns whenever both wait for the queue.
	count := map[int]int{}
	for _, n := range order {
		count[n]++
		if count[n] == messages {
			if other := count[3-n]; other < messages/2 {
				t.Fatalf("channel %d sent all %d messages while channel %d sent only %d", n, messages, 3-n, other)
			}
			return
		}
	}
}
