package soloistclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type Config struct {
	WebSocketURL string
	DataDir      string
}

type Status struct {
	Configured bool   `json:"configured"`
	Connected  bool   `json:"connected"`
	LoggedIn   *bool  `json:"logged_in"`
	LastEvent  string `json:"last_event,omitempty"`
	LastError  string `json:"error,omitempty"`
}

type Client struct {
	webSocketURL string
	dataDir      string
	logger       *log.Logger

	mu        sync.RWMutex
	connected bool
	authKnown bool
	loggedIn  bool
	lastEvent string
	lastError string
}

func New(cfg Config, logger *log.Logger) *Client {
	if logger == nil {
		logger = log.Default()
	}

	return &Client{
		webSocketURL: cfg.WebSocketURL,
		dataDir:      cfg.DataDir,
		logger:       logger,
	}
}

// Status returns a concurrency-safe snapshot for health reporting.
func (c *Client) Status() Status {
	c.mu.RLock()
	defer c.mu.RUnlock()

	status := Status{
		Configured: c.webSocketURL != "" || c.dataDir != "",
		Connected:  c.connected,
		LastEvent:  c.lastEvent,
		LastError:  c.lastError,
	}
	if c.authKnown {
		loggedIn := c.loggedIn
		status.LoggedIn = &loggedIn
	}
	return status
}

// Run connects to Soloist and reconnects with exponential backoff until ctx is
// canceled. Soloist must be started separately with its WebSocket API enabled.
func (c *Client) Run(ctx context.Context) {
	const (
		initialBackoff = 500 * time.Millisecond
		maxBackoff     = 10 * time.Second
	)

	backoff := initialBackoff
	for {
		if ctx.Err() != nil {
			return
		}

		endpoint, err := c.endpoint()
		if err != nil {
			c.setDisconnected(err)
			c.logger.Printf("Soloist unavailable: %v; retrying in %s", err, backoff)
			if !wait(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, maxBackoff)
			continue
		}

		dialer := websocket.Dialer{
			HandshakeTimeout: 5 * time.Second,
		}
		conn, _, err := dialer.DialContext(ctx, endpoint, nil)
		if err != nil {
			c.setDisconnected(err)
			c.logger.Printf("Soloist connection failed: %v; retrying in %s", err, backoff)
			if !wait(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, maxBackoff)
			continue
		}

		backoff = initialBackoff
		c.setConnected()
		c.logger.Printf("connected to Soloist WebSocket at %s", endpoint)

		readDone := make(chan error, 1)
		go func() {
			readDone <- c.readEvents(conn)
		}()

		select {
		case <-ctx.Done():
			_ = conn.Close()
			<-readDone
			return
		case err := <-readDone:
			_ = conn.Close()
			if ctx.Err() != nil {
				return
			}
			c.setDisconnected(err)
			c.logger.Printf("Soloist WebSocket disconnected: %v; retrying in %s", err, backoff)
			if !wait(ctx, backoff) {
				return
			}
			backoff = nextBackoff(backoff, maxBackoff)
		}
	}
}

func (c *Client) endpoint() (string, error) {
	if c.webSocketURL != "" {
		if err := validateLocalWebSocketURL(c.webSocketURL); err != nil {
			return "", err
		}
		return c.webSocketURL, nil
	}
	if c.dataDir == "" {
		return "", errors.New("Soloist endpoint is not configured; set SOLOIST_WS_URL or SOLOIST_DATA_DIR")
	}

	addressBytes, err := os.ReadFile(filepath.Join(c.dataDir, "ws.addr"))
	if err != nil {
		return "", fmt.Errorf("read Soloist ws.addr: %w", err)
	}
	portBytes, err := os.ReadFile(filepath.Join(c.dataDir, "ws.port"))
	if err != nil {
		return "", fmt.Errorf("read Soloist ws.port: %w", err)
	}

	address := strings.TrimSpace(string(addressBytes))
	portText := strings.TrimSpace(string(portBytes))
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("invalid Soloist WebSocket port %q", portText)
	}
	if !isLoopbackHost(address) {
		return "", fmt.Errorf("Soloist WebSocket bind address %q is not loopback; refusing a non-local connection", address)
	}

	endpoint := "ws://" + net.JoinHostPort(address, strconv.Itoa(port))
	if err := validateLocalWebSocketURL(endpoint); err != nil {
		return "", err
	}
	return endpoint, nil
}

func validateLocalWebSocketURL(raw string) error {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return fmt.Errorf("invalid Soloist WebSocket URL: %w", err)
	}
	if parsed.Scheme != "ws" || parsed.Hostname() == "" || parsed.Port() == "" {
		return errors.New("Soloist WebSocket URL must include ws://, a loopback host, and a port")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("Soloist WebSocket URL must not include credentials, a query, or a fragment")
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return errors.New("Soloist WebSocket URL must not include a path")
	}
	if !isLoopbackHost(parsed.Hostname()) {
		return fmt.Errorf("Soloist WebSocket host %q is not loopback; refusing a non-local connection", parsed.Hostname())
	}
	return nil
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c *Client) readEvents(conn *websocket.Conn) error {
	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		if err := c.handleEvent(message); err != nil {
			c.setError(err)
			c.logger.Printf("invalid Soloist event: %v", err)
		}
	}
}

func (c *Client) handleEvent(message []byte) error {
	var event struct {
		Type     string `json:"type"`
		LoggedIn *bool  `json:"logged_in"`
	}
	if err := json.Unmarshal(message, &event); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	if event.Type == "" {
		return errors.New("event is missing its type")
	}

	c.mu.Lock()
	c.lastEvent = event.Type
	c.lastError = ""
	if event.Type == "auth_state" {
		if event.LoggedIn == nil {
			c.mu.Unlock()
			return errors.New("auth_state event is missing logged_in")
		}
		c.loggedIn = *event.LoggedIn
		c.authKnown = true
	}
	loggedIn := c.loggedIn
	authKnown := c.authKnown
	c.mu.Unlock()

	if event.Type == "auth_state" {
		c.logger.Printf("Soloist authentication state changed: logged_in=%t", loggedIn)
	} else if event.Type == "playback_state" && authKnown {
		c.logger.Printf("received Soloist playback_state (logged_in=%t)", loggedIn)
	}
	return nil
}

func (c *Client) setConnected() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = true
	c.authKnown = false
	c.loggedIn = false
	c.lastError = ""
}

func (c *Client) setDisconnected(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = false
	c.authKnown = false
	c.loggedIn = false
	c.lastError = err.Error()
}

func (c *Client) setError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastError = err.Error()
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextBackoff(current, maximum time.Duration) time.Duration {
	current *= 2
	if current > maximum {
		return maximum
	}
	return current
}
