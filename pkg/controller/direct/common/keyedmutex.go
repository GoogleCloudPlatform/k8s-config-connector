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
	"sync"
)

// KeyedMutex provides synchronization keyed by a string identifier.
// It allows serializing operations targeting the same key while allowing
// operations targeting different keys to proceed concurrently.
type KeyedMutex struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// NewKeyedMutex returns a new KeyedMutex.
func NewKeyedMutex() *KeyedMutex {
	return &KeyedMutex{
		locks: make(map[string]*sync.Mutex),
	}
}

func (m *KeyedMutex) get(key string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.locks[key]
	if !ok {
		entry = &sync.Mutex{}
		m.locks[key] = entry
	}
	return entry
}

// Lock acquires the mutex associated with the given key.
func (m *KeyedMutex) Lock(key string) {
	m.get(key).Lock()
}

// Unlock releases the mutex associated with the given key.
func (m *KeyedMutex) Unlock(key string) {
	m.get(key).Unlock()
}

// TryLock attempts to acquire the mutex associated with the given key.
// It returns true if the lock was acquired, false otherwise.
func (m *KeyedMutex) TryLock(key string) bool {
	return m.get(key).TryLock()
}

// LockedCall executes fn while holding the lock for the given key.
func (m *KeyedMutex) LockedCall(key string, fn func() error) error {
	m.Lock(key)
	defer m.Unlock(key)
	return fn()
}
