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
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyedMutex_SerializesSameKey(t *testing.T) {
	km := NewKeyedMutex()
	key := "test-key"

	var active int32
	var maxActive int32
	var wg sync.WaitGroup

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			km.Lock(key)
			defer km.Unlock(key)

			cur := atomic.AddInt32(&active, 1)
			for {
				old := atomic.LoadInt32(&maxActive)
				if cur <= old || atomic.CompareAndSwapInt32(&maxActive, old, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			atomic.AddInt32(&active, -1)
		}()
	}

	wg.Wait()

	if maxActive != 1 {
		t.Errorf("expected max concurrent critical sections to be 1, got %d", maxActive)
	}
}

func TestKeyedMutex_AllowsDifferentKeysConcurrently(t *testing.T) {
	km := NewKeyedMutex()

	km.Lock("key-1")
	defer km.Unlock("key-1")

	// Attempting to lock key-2 should succeed immediately and not block on key-1
	acquired := make(chan bool)
	go func() {
		km.Lock("key-2")
		defer km.Unlock("key-2")
		acquired <- true
	}()

	select {
	case <-acquired:
		// Succeeded as expected
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for lock on different key; different keys should not block each other")
	}
}

func TestKeyedMutex_TryLock(t *testing.T) {
	km := NewKeyedMutex()
	key := "trylock-key"

	if !km.TryLock(key) {
		t.Fatal("expected TryLock to succeed on unlocked key")
	}

	if km.TryLock(key) {
		t.Fatal("expected TryLock to fail when key is already locked")
	}

	km.Unlock(key)

	if !km.TryLock(key) {
		t.Fatal("expected TryLock to succeed after key is unlocked")
	}
	km.Unlock(key)
}

func TestKeyedMutex_LockedCall(t *testing.T) {
	km := NewKeyedMutex()
	key := "locked-call-key"

	called := false
	err := km.LockedCall(key, func() error {
		called = true
		if km.TryLock(key) {
			t.Error("expected key to be locked inside LockedCall")
			km.Unlock(key)
		}
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !called {
		t.Fatal("expected fn to be called")
	}

	if !km.TryLock(key) {
		t.Fatal("expected key to be unlocked after LockedCall")
	}
	km.Unlock(key)
}

func TestKeyedMutex_HoldersAndWaitersCleanup(t *testing.T) {
	km := NewKeyedMutex()
	key := "cleanup-key"

	const numGoroutines = 10
	var wg sync.WaitGroup
	started := make(chan struct{})
	gate := make(chan struct{})

	// Launch multiple goroutines contending for the same key
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			if id == 0 {
				close(started)
			}
			km.Lock(key)
			defer km.Unlock(key)

			// Wait at gate to ensure waiters queue up behind holder
			if id == 0 {
				<-gate
			}
		}(i)
	}

	<-started
	// Give a brief moment for other goroutines to queue as waiters
	time.Sleep(10 * time.Millisecond)

	// Verify key is tracked while in use
	if km.Count() != 1 {
		t.Errorf("expected 1 key tracked while locked, got %d", km.Count())
	}

	// Release the holder
	close(gate)
	wg.Wait()

	// Once all holders and waiters complete, the key must be cleaned up
	if km.Count() != 0 {
		t.Errorf("expected 0 keys tracked after all holders and waiters unlocked, got %d", km.Count())
	}
}

func TestKeyedMutex_ManyKeysBounded(t *testing.T) {
	km := NewKeyedMutex()

	const numKeys = 50
	var wg sync.WaitGroup

	for i := 0; i < numKeys; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := time.Now().Format(time.RFC3339Nano)
			km.Lock(key)
			time.Sleep(1 * time.Millisecond)
			km.Unlock(key)
		}(i)
	}

	wg.Wait()

	if km.Count() != 0 {
		t.Errorf("expected 0 keys tracked after all goroutines finished, got %d", km.Count())
	}
}

func TestKeyedMutex_TryLockCleanup(t *testing.T) {
	km := NewKeyedMutex()
	key := "trylock-cleanup-key"

	if !km.TryLock(key) {
		t.Fatal("expected TryLock to succeed")
	}
	if km.Count() != 1 {
		t.Errorf("expected 1 key tracked, got %d", km.Count())
	}

	// Another TryLock on same key should fail and not alter ref count
	if km.TryLock(key) {
		t.Fatal("expected TryLock to fail on held key")
	}
	if km.Count() != 1 {
		t.Errorf("expected 1 key tracked, got %d", km.Count())
	}

	km.Unlock(key)
	if km.Count() != 0 {
		t.Errorf("expected 0 keys tracked after unlock, got %d", km.Count())
	}
}
