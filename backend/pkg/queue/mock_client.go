package queue

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type zSetEntry struct {
	member string
	score  float64
}

// MockRedisClient provides an in-memory, thread-safe implementation of RedisClient
// with support for simulating connection outages and network failures
type MockRedisClient struct {
	mu          sync.RWMutex
	cond        *sync.Cond
	connected   bool
	strings     map[string]string
	expirations map[string]time.Time
	lists       map[string][]string
	sortedSets  map[string][]zSetEntry
	hashes      map[string]map[string]string
}

// NewMockRedisClient initializes a fresh in-memory Redis test client
func NewMockRedisClient() *MockRedisClient {
	m := &MockRedisClient{
		connected:   true,
		strings:     make(map[string]string),
		expirations: make(map[string]time.Time),
		lists:       make(map[string][]string),
		sortedSets:  make(map[string][]zSetEntry),
		hashes:      make(map[string]map[string]string),
	}
	m.cond = sync.NewCond(&m.mu)
	return m
}

// SetConnected simulates Redis outages or restorations
func (m *MockRedisClient) SetConnected(connected bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connected = connected
	m.cond.Broadcast() // Wake up any blocking operations
}

func (m *MockRedisClient) IsConnected() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.connected
}

func (m *MockRedisClient) Ping(ctx context.Context) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if !m.connected {
		return ErrRedisUnavailable
	}
	return nil
}

func (m *MockRedisClient) Close() error {
	m.SetConnected(false)
	return nil
}

func (m *MockRedisClient) isExpired(key string) bool {
	if exp, ok := m.expirations[key]; ok {
		if time.Now().After(exp) {
			delete(m.strings, key)
			delete(m.lists, key)
			delete(m.sortedSets, key)
			delete(m.hashes, key)
			delete(m.expirations, key)
			return true
		}
	}
	return false
}

func (m *MockRedisClient) Get(ctx context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return "", ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return "", ErrKeyNotFound
	}
	val, ok := m.strings[key]
	if !ok {
		return "", ErrKeyNotFound
	}
	return val, nil
}

func (m *MockRedisClient) Set(ctx context.Context, key string, val string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return ErrRedisUnavailable
	}
	m.strings[key] = val
	if ttl > 0 {
		m.expirations[key] = time.Now().Add(ttl)
	} else {
		delete(m.expirations, key)
	}
	return nil
}

func (m *MockRedisClient) Del(ctx context.Context, keys ...string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return 0, ErrRedisUnavailable
	}
	var count int64
	for _, k := range keys {
		deleted := false
		if _, ok := m.strings[k]; ok {
			delete(m.strings, k)
			deleted = true
		}
		if _, ok := m.lists[k]; ok {
			delete(m.lists, k)
			deleted = true
		}
		if _, ok := m.sortedSets[k]; ok {
			delete(m.sortedSets, k)
			deleted = true
		}
		if _, ok := m.hashes[k]; ok {
			delete(m.hashes, k)
			deleted = true
		}
		delete(m.expirations, k)
		if deleted {
			count++
		}
	}
	return count, nil
}

func (m *MockRedisClient) RPush(ctx context.Context, key string, values ...string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return 0, ErrRedisUnavailable
	}
	m.isExpired(key)
	m.lists[key] = append(m.lists[key], values...)
	length := int64(len(m.lists[key]))
	m.cond.Broadcast()
	return length, nil
}

func (m *MockRedisClient) LPop(ctx context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return "", ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return "", ErrNilReply
	}
	items, ok := m.lists[key]
	if !ok || len(items) == 0 {
		return "", ErrNilReply
	}
	val := items[0]
	m.lists[key] = items[1:]
	return val, nil
}

func (m *MockRedisClient) BLPop(ctx context.Context, timeout time.Duration, keys ...string) (string, string, error) {
	deadline := time.Now().Add(timeout)
	hasTimeout := timeout > 0

	for {
		m.mu.Lock()
		if !m.connected {
			m.mu.Unlock()
			return "", "", ErrRedisUnavailable
		}

		select {
		case <-ctx.Done():
			m.mu.Unlock()
			return "", "", ctx.Err()
		default:
		}

		for _, k := range keys {
			if m.isExpired(k) {
				continue
			}
			items, ok := m.lists[k]
			if ok && len(items) > 0 {
				val := items[0]
				m.lists[k] = items[1:]
				m.mu.Unlock()
				return k, val, nil
			}
		}

		if hasTimeout && time.Now().After(deadline) {
			m.mu.Unlock()
			return "", "", ErrNilReply
		}

		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func (m *MockRedisClient) ZAdd(ctx context.Context, key string, score float64, member string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return ErrRedisUnavailable
	}
	m.isExpired(key)

	entries := m.sortedSets[key]
	found := false
	for i, e := range entries {
		if e.member == member {
			entries[i].score = score
			found = true
			break
		}
	}
	if !found {
		entries = append(entries, zSetEntry{member: member, score: score})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].score < entries[j].score
	})
	m.sortedSets[key] = entries
	return nil
}

func (m *MockRedisClient) ZRangeByScore(ctx context.Context, key string, min, max float64, offset, count int64) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return nil, ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return []string{}, nil
	}

	entries := m.sortedSets[key]
	var matched []string
	for _, e := range entries {
		if e.score >= min && e.score <= max {
			matched = append(matched, e.member)
		}
	}

	if offset > 0 {
		if offset >= int64(len(matched)) {
			return []string{}, nil
		}
		matched = matched[offset:]
	}

	if count > 0 && count < int64(len(matched)) {
		matched = matched[:count]
	}

	return matched, nil
}

func (m *MockRedisClient) ZRem(ctx context.Context, key string, members ...string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return 0, ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return 0, nil
	}

	memberMap := make(map[string]bool)
	for _, mem := range members {
		memberMap[mem] = true
	}

	entries := m.sortedSets[key]
	var remaining []zSetEntry
	var removed int64
	for _, e := range entries {
		if memberMap[e.member] {
			removed++
		} else {
			remaining = append(remaining, e)
		}
	}
	m.sortedSets[key] = remaining
	return removed, nil
}

func (m *MockRedisClient) HSet(ctx context.Context, key string, fields map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return ErrRedisUnavailable
	}
	m.isExpired(key)

	h, ok := m.hashes[key]
	if !ok {
		h = make(map[string]string)
		m.hashes[key] = h
	}
	for k, v := range fields {
		h[k] = v
	}
	return nil
}

func (m *MockRedisClient) HGet(ctx context.Context, key, field string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return "", ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return "", ErrKeyNotFound
	}
	h, ok := m.hashes[key]
	if !ok {
		return "", ErrKeyNotFound
	}
	val, exists := h[field]
	if !exists {
		return "", ErrKeyNotFound
	}
	return val, nil
}

func (m *MockRedisClient) HGetAll(ctx context.Context, key string) (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return nil, ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return make(map[string]string), nil
	}
	h, ok := m.hashes[key]
	if !ok {
		return make(map[string]string), nil
	}
	copyMap := make(map[string]string, len(h))
	for k, v := range h {
		copyMap[k] = v
	}
	return copyMap, nil
}

func (m *MockRedisClient) HDel(ctx context.Context, key string, fields ...string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return 0, ErrRedisUnavailable
	}
	if m.isExpired(key) {
		return 0, nil
	}
	h, ok := m.hashes[key]
	if !ok {
		return 0, nil
	}
	var count int64
	for _, f := range fields {
		if _, exists := h[f]; exists {
			delete(h, f)
			count++
		}
	}
	return count, nil
}

func (m *MockRedisClient) Keys(ctx context.Context, pattern string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.connected {
		return nil, ErrRedisUnavailable
	}

	keySet := make(map[string]bool)
	for k := range m.strings {
		if !m.isExpired(k) {
			keySet[k] = true
		}
	}
	for k := range m.lists {
		if !m.isExpired(k) {
			keySet[k] = true
		}
	}
	for k := range m.sortedSets {
		if !m.isExpired(k) {
			keySet[k] = true
		}
	}
	for k := range m.hashes {
		if !m.isExpired(k) {
			keySet[k] = true
		}
	}

	var matched []string
	for k := range keySet {
		if pattern == "*" {
			matched = append(matched, k)
			continue
		}
		if match, _ := filepath.Match(pattern, k); match {
			matched = append(matched, k)
		} else if strings.HasSuffix(pattern, "*") && strings.HasPrefix(k, strings.TrimSuffix(pattern, "*")) {
			matched = append(matched, k)
		}
	}
	sort.Strings(matched)
	return matched, nil
}
