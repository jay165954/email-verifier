package queue

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RESPClient connects to a real Redis instance using the Redis Serialization Protocol (RESP)
type RESPClient struct {
	addr          string
	password      string
	dbIndex       int
	useTLS        bool
	tlsServerName string
	timeout       time.Duration
	mu            sync.Mutex
	conn          net.Conn
	reader        *bufio.Reader
	connected     bool
	lastAttempt   time.Time
}

// NewRESPClient parses a redis URL (e.g. "rediss://:pass@host:6379/0", "redis://:pass@localhost:6379/0", or "localhost:6379")
func NewRESPClient(redisURL string, timeout time.Duration) *RESPClient {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	addr := "localhost:6379"
	password := ""
	dbIndex := 0
	useTLS := false
	tlsServerName := ""

	if strings.HasPrefix(redisURL, "rediss://") || strings.HasPrefix(redisURL, "redis://") {
		useTLS = strings.HasPrefix(redisURL, "rediss://")
		if parsed, err := url.Parse(redisURL); err == nil {
			hostname := parsed.Hostname()
			port := parsed.Port()
			if port == "" {
				port = "6379"
			}
			if hostname != "" {
				addr = net.JoinHostPort(hostname, port)
				tlsServerName = hostname
			}
			if pass, hasPass := parsed.User.Password(); hasPass {
				password = pass
			}
			path := strings.TrimPrefix(parsed.Path, "/")
			if path != "" {
				if db, err := strconv.Atoi(path); err == nil {
					dbIndex = db
				}
			}
		}
	} else if redisURL != "" {
		addr = redisURL
		if !strings.Contains(addr, ":") {
			addr += ":6379"
		}
	}

	client := &RESPClient{
		addr:          addr,
		password:      password,
		dbIndex:       dbIndex,
		useTLS:        useTLS,
		tlsServerName: tlsServerName,
		timeout:       timeout,
	}

	// Attempt initial non-blocking connection
	_ = client.connect()
	return client
}

// connect establishes connection (with TLS if configured) and runs AUTH / SELECT if needed
func (c *RESPClient) connect() error {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.connected = false

	d := net.Dialer{Timeout: c.timeout}
	var conn net.Conn
	var err error

	if c.useTLS {
		tlsConfig := &tls.Config{
			ServerName: c.tlsServerName,
			MinVersion: tls.VersionTLS12,
		}
		conn, err = tls.DialWithDialer(&d, "tcp", c.addr, tlsConfig)
	} else {
		conn, err = d.Dial("tcp", c.addr)
	}

	if err != nil {
		c.lastAttempt = time.Now()
		return fmt.Errorf("%w: %v", ErrRedisUnavailable, err)
	}

	c.conn = conn
	c.reader = bufio.NewReader(conn)
	c.connected = true

	// Optional authentication
	if c.password != "" {
		if _, err := c.execRaw("AUTH", c.password); err != nil {
			_ = c.conn.Close()
			c.connected = false
			return err
		}
	}

	// Optional DB selection
	if c.dbIndex > 0 {
		if _, err := c.execRaw("SELECT", strconv.Itoa(c.dbIndex)); err != nil {
			_ = c.conn.Close()
			c.connected = false
			return err
		}
	}

	return nil
}

func (c *RESPClient) ensureConnection() error {
	if c.connected && c.conn != nil {
		return nil
	}
	// Debounce rapid reconnect attempts during persistent outage
	if time.Since(c.lastAttempt) < 1*time.Second {
		return ErrRedisUnavailable
	}
	return c.connect()
}

func (c *RESPClient) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

func (c *RESPClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connected = false
	if c.conn != nil {
		err := c.conn.Close()
		c.conn = nil
		return err
	}
	return nil
}

// formatRESPCommand converts arguments into a RESP array of bulk strings
func formatRESPCommand(args ...string) []byte {
	var sb strings.Builder
	sb.WriteString("*" + strconv.Itoa(len(args)) + "\r\n")
	for _, arg := range args {
		sb.WriteString("$" + strconv.Itoa(len(arg)) + "\r\n")
		sb.WriteString(arg + "\r\n")
	}
	return []byte(sb.String())
}

// execRaw sends command and parses reply
func (c *RESPClient) execRaw(args ...string) (interface{}, error) {
	if err := c.ensureConnection(); err != nil {
		return nil, err
	}

	cmdBytes := formatRESPCommand(args...)
	_ = c.conn.SetDeadline(time.Now().Add(c.timeout))

	if _, err := c.conn.Write(cmdBytes); err != nil {
		c.connected = false
		_ = c.conn.Close()
		return nil, fmt.Errorf("%w: write error: %v", ErrRedisUnavailable, err)
	}

	return c.parseReply()
}

func (c *RESPClient) parseReply() (interface{}, error) {
	line, err := c.reader.ReadString('\n')
	if err != nil {
		c.connected = false
		if c.conn != nil {
			_ = c.conn.Close()
		}
		return nil, fmt.Errorf("%w: read error: %v", ErrRedisUnavailable, err)
	}

	line = strings.TrimSuffix(line, "\r\n")
	if len(line) == 0 {
		return nil, errors.New("empty RESP reply")
	}

	prefix := line[0]
	payload := line[1:]

	switch prefix {
	case '+': // Simple string
		return payload, nil
	case '-': // Error
		return nil, errors.New(payload)
	case ':': // Integer
		return strconv.ParseInt(payload, 10, 64)
	case '$': // Bulk string
		length, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if length == -1 {
			return nil, ErrNilReply
		}
		buf := make([]byte, length+2) // data + \r\n
		if _, err := io.ReadFull(c.reader, buf); err != nil {
			c.connected = false
			return nil, err
		}
		return string(buf[:length]), nil
	case '*': // Array
		count, err := strconv.Atoi(payload)
		if err != nil {
			return nil, err
		}
		if count == -1 {
			return nil, ErrNilReply
		}
		arr := make([]interface{}, count)
		for i := 0; i < count; i++ {
			elem, err := c.parseReply()
			if err != nil && !errors.Is(err, ErrNilReply) {
				return nil, err
			}
			arr[i] = elem
		}
		return arr, nil
	default:
		return nil, fmt.Errorf("unknown RESP reply prefix: %c", prefix)
	}
}

func (c *RESPClient) Ping(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("PING")
	if err != nil {
		return err
	}
	if str, ok := res.(string); ok && str == "PONG" {
		return nil
	}
	return nil
}

func (c *RESPClient) Get(ctx context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("GET", key)
	if err != nil {
		if errors.Is(err, ErrNilReply) {
			return "", ErrKeyNotFound
		}
		return "", err
	}
	if str, ok := res.(string); ok {
		return str, nil
	}
	return "", ErrKeyNotFound
}

func (c *RESPClient) Set(ctx context.Context, key string, val string, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var args []string
	if ttl > 0 {
		seconds := int64(ttl.Seconds())
		if seconds < 1 {
			seconds = 1
		}
		args = []string{"SET", key, val, "EX", strconv.FormatInt(seconds, 10)}
	} else {
		args = []string{"SET", key, val}
	}
	_, err := c.execRaw(args...)
	return err
}

func (c *RESPClient) Del(ctx context.Context, keys ...string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	args := append([]string{"DEL"}, keys...)
	res, err := c.execRaw(args...)
	if err != nil {
		return 0, err
	}
	if count, ok := res.(int64); ok {
		return count, nil
	}
	return 0, nil
}

func (c *RESPClient) RPush(ctx context.Context, key string, values ...string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	args := append([]string{"RPUSH", key}, values...)
	res, err := c.execRaw(args...)
	if err != nil {
		return 0, err
	}
	if length, ok := res.(int64); ok {
		return length, nil
	}
	return 0, nil
}

func (c *RESPClient) LPop(ctx context.Context, key string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("LPOP", key)
	if err != nil {
		return "", err
	}
	if str, ok := res.(string); ok {
		return str, nil
	}
	return "", ErrNilReply
}

func (c *RESPClient) BLPop(ctx context.Context, timeout time.Duration, keys ...string) (string, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	timeoutSec := int(timeout.Seconds())
	if timeoutSec < 1 && timeout > 0 {
		timeoutSec = 1
	}
	args := append([]string{"BLPOP"}, keys...)
	args = append(args, strconv.Itoa(timeoutSec))

	res, err := c.execRaw(args...)
	if err != nil {
		return "", "", err
	}
	if arr, ok := res.([]interface{}); ok && len(arr) >= 2 {
		k, _ := arr[0].(string)
		v, _ := arr[1].(string)
		return k, v, nil
	}
	return "", "", ErrNilReply
}

func (c *RESPClient) ZAdd(ctx context.Context, key string, score float64, member string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	scoreStr := strconv.FormatFloat(score, 'f', -1, 64)
	_, err := c.execRaw("ZADD", key, scoreStr, member)
	return err
}

func (c *RESPClient) ZRangeByScore(ctx context.Context, key string, min, max float64, offset, count int64) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	minStr := strconv.FormatFloat(min, 'f', -1, 64)
	maxStr := strconv.FormatFloat(max, 'f', -1, 64)

	var args []string
	if count > 0 {
		args = []string{"ZRANGEBYSCORE", key, minStr, maxStr, "LIMIT", strconv.FormatInt(offset, 10), strconv.FormatInt(count, 10)}
	} else {
		args = []string{"ZRANGEBYSCORE", key, minStr, maxStr}
	}

	res, err := c.execRaw(args...)
	if err != nil {
		return nil, err
	}

	var results []string
	if arr, ok := res.([]interface{}); ok {
		for _, item := range arr {
			if str, ok := item.(string); ok {
				results = append(results, str)
			}
		}
	}
	return results, nil
}

func (c *RESPClient) ZRem(ctx context.Context, key string, members ...string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	args := append([]string{"ZREM", key}, members...)
	res, err := c.execRaw(args...)
	if err != nil {
		return 0, err
	}
	if count, ok := res.(int64); ok {
		return count, nil
	}
	return 0, nil
}

func (c *RESPClient) HSet(ctx context.Context, key string, fields map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var args []string
	args = append(args, "HSET", key)
	for k, v := range fields {
		args = append(args, k, v)
	}
	_, err := c.execRaw(args...)
	return err
}

func (c *RESPClient) HGet(ctx context.Context, key, field string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("HGET", key, field)
	if err != nil {
		if errors.Is(err, ErrNilReply) {
			return "", ErrKeyNotFound
		}
		return "", err
	}
	if str, ok := res.(string); ok {
		return str, nil
	}
	return "", ErrKeyNotFound
}

func (c *RESPClient) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("HGETALL", key)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	if arr, ok := res.([]interface{}); ok {
		for i := 0; i+1 < len(arr); i += 2 {
			k, _ := arr[i].(string)
			v, _ := arr[i+1].(string)
			out[k] = v
		}
	}
	return out, nil
}

func (c *RESPClient) HDel(ctx context.Context, key string, fields ...string) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	args := append([]string{"HDEL", key}, fields...)
	res, err := c.execRaw(args...)
	if err != nil {
		return 0, err
	}
	if count, ok := res.(int64); ok {
		return count, nil
	}
	return 0, nil
}

func (c *RESPClient) Keys(ctx context.Context, pattern string) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	res, err := c.execRaw("KEYS", pattern)
	if err != nil {
		return nil, err
	}
	var results []string
	if arr, ok := res.([]interface{}); ok {
		for _, item := range arr {
			if str, ok := item.(string); ok {
				results = append(results, str)
			}
		}
	}
	return results, nil
}
