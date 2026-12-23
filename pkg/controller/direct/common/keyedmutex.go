// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package common

import (
	"fmt"
	"sync"
)

type refEntry struct {
	mu  sync.Mutex
	ref int // number of holders + waiters
}

// KeyedMutex provides synchronization keyed by a string identifier.
// It allows serializing operations targeting the same key while allowing
// operations targeting different keys to proceed concurrently.
// It uses reference counting to clean up entries when no holders or waiters remain,
// preventing unbounded memory growth.
type KeyedMutex struct {
	mu    sync.Mutex
	locks map[string]*refEntry
}

// NewKeyedMutex returns a new KeyedMutex.
func NewKeyedMutex() *KeyedMutex {
	return &KeyedMutex{
		locks: make(map[string]*refEntry),
	}
}

// Lock acquires the mutex associated with the given key.
// It increments the reference count for the key and blocks until the lock is acquired.
func (m *KeyedMutex) Lock(key string) {
	m.mu.Lock()
	entry, ok := m.locks[key]
	if !ok {
		entry = &refEntry{}
		m.locks[key] = entry
	}
	entry.ref++
	m.mu.Unlock()

	entry.mu.Lock()
}

// Unlock releases the mutex associated with the given key.
// It decrements the reference count and removes the key from the map when no holders or waiters remain.
func (m *KeyedMutex) Unlock(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.locks[key]
	if !ok {
		panic(fmt.Sprintf("keyedmutex: unlock of untracked key %q", key))
	}
	entry.ref--
	if entry.ref < 0 {
		delete(m.locks, key)
		panic(fmt.Sprintf("keyedmutex: negative ref count for key %q", key))
	}
	if entry.ref == 0 {
		delete(m.locks, key)
	}
	entry.mu.Unlock()
}

// TryLock attempts to acquire the mutex associated with the given key.
// It returns true if the lock was acquired, false otherwise.
func (m *KeyedMutex) TryLock(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, ok := m.locks[key]
	if !ok {
		entry = &refEntry{ref: 1}
		entry.mu.Lock()
		m.locks[key] = entry
		return true
	}
	if !entry.mu.TryLock() {
		return false
	}
	entry.ref++
	return true
}

// Count returns the number of keys currently tracked in the map.
// This is useful for testing and verifying cleanup.
func (m *KeyedMutex) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.locks)
}

// LockedCall executes fn while holding the lock for the given key.
func (m *KeyedMutex) LockedCall(key string, fn func() error) error {
	m.Lock(key)
	defer m.Unlock(key)
	return fn()
}
