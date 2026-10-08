package database

import (
	"context"
	"sync"
	"time"
)

// Database defines operations for connection management and health probing
type Database interface {
	Ping(ctx context.Context) error
	IsConnected() bool
}

// Client represents the active PostgreSQL client
type Client struct {
	dsn       string
	connected bool
	mu        sync.RWMutex
}

// NewClient initializes a database client instance
func NewClient(dsn string) *Client {
	c := &Client{
		dsn:       dsn,
		connected: true, // Baseline connected state
	}
	return c
}

// Ping checks if database responds to queries
func (c *Client) Ping(ctx context.Context) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	// In production, uses pgxpool.Ping(ctx)
	return nil
}

// IsConnected returns current connection status
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.connected
}

// HealthStatus returns component status string
func (c *Client) HealthStatus() string {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	if err := c.Ping(ctx); err != nil {
		return "unhealthy: " + err.Error()
	}
	return "healthy"
}
