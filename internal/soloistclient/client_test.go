package soloistclient

import (
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRunReadsSoloistAuthenticationAndPlaybackEvents(t *testing.T) {
	upgrader := websocket.Upgrader{}
	connected := make(chan struct{})
	var connectedOnce sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		connectedOnce.Do(func() { close(connected) })
		_ = conn.WriteJSON(map[string]any{"type": "auth_state", "logged_in": true})
		_ = conn.WriteJSON(map[string]any{"type": "playback_state", "status": "paused"})
		_, _, _ = conn.ReadMessage()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := New(Config{
		WebSocketURL: "ws" + strings.TrimPrefix(server.URL, "http"),
	}, log.New(io.Discard, "", 0))
	done := make(chan struct{})
	go func() {
		client.Run(ctx)
		close(done)
	}()

	select {
	case <-connected:
	case <-time.After(2 * time.Second):
		t.Fatal("Soloist client did not connect")
	}

	waitFor(t, func() bool {
		status := client.Status()
		return status.Connected && status.LoggedIn != nil && *status.LoggedIn && status.LastEvent == "playback_state"
	})

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Soloist client did not stop after cancellation")
	}
}

func TestRunReconnectsAfterDisconnect(t *testing.T) {
	upgrader := websocket.Upgrader{}
	var connections atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		if connections.Add(1) == 1 {
			return
		}
		_ = conn.WriteJSON(map[string]any{"type": "auth_state", "logged_in": true})
		_, _, _ = conn.ReadMessage()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	client := New(Config{
		WebSocketURL: "ws" + strings.TrimPrefix(server.URL, "http"),
	}, log.New(io.Discard, "", 0))
	done := make(chan struct{})
	go func() {
		client.Run(ctx)
		close(done)
	}()

	waitFor(t, func() bool {
		status := client.Status()
		return connections.Load() >= 2 && status.Connected && status.LoggedIn != nil && *status.LoggedIn
	})

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Soloist client did not stop after cancellation")
	}
}

func TestEndpointDiscoversPortFromSoloistDataDirectory(t *testing.T) {
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "ws.addr"), []byte("127.0.0.1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "ws.port"), []byte("45678\n"), 0600); err != nil {
		t.Fatal(err)
	}

	client := New(Config{DataDir: dataDir}, log.New(io.Discard, "", 0))
	endpoint, err := client.endpoint()
	if err != nil {
		t.Fatalf("endpoint() error = %v", err)
	}
	if endpoint != "ws://127.0.0.1:45678" {
		t.Fatalf("endpoint() = %q, want ws://127.0.0.1:45678", endpoint)
	}
}

func TestEndpointRejectsNonLoopbackURL(t *testing.T) {
	client := New(Config{WebSocketURL: "ws://192.0.2.1:1234"}, log.New(io.Discard, "", 0))
	if _, err := client.endpoint(); err == nil {
		t.Fatal("endpoint() accepted a non-loopback host")
	}
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
