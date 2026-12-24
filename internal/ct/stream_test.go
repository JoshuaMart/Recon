package ct

import (
	"context"
	"net"
	"testing"
	"time"
)

// A feed that takes the connection and never answers must not hold the loop:
// it would neither reconnect nor say why.
func TestASilentFeedIsGivenUp(t *testing.T) {
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := dial(ctx, "ws://"+l.Addr().String(), 50*time.Millisecond); err == nil {
		t.Fatal("a feed that never answers was taken as connected")
	}
	if ctx.Err() != nil {
		t.Fatal("the handshake has no limit of its own")
	}
}
