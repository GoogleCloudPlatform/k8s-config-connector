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

package e2e

import (
	"fmt"
	"slices"
	"testing"
)

func TestLoadShardConfig(t *testing.T) {
	tests := []struct {
		name    string
		index   string
		total   string
		want    shardConfig
		wantErr bool
	}{
		{
			name: "unset disables sharding",
			want: shardConfig{index: 0, total: 1},
		},
		{
			name:  "valid shard 0 of 3",
			index: "0",
			total: "3",
			want:  shardConfig{index: 0, total: 3},
		},
		{
			name:  "valid shard 2 of 3",
			index: "2",
			total: "3",
			want:  shardConfig{index: 2, total: 3},
		},
		{
			name:  "valid single shard 0 of 1",
			index: "0",
			total: "1",
			want:  shardConfig{index: 0, total: 1},
		},
		{
			name:    "only index set",
			index:   "0",
			wantErr: true,
		},
		{
			name:    "only total set",
			total:   "3",
			wantErr: true,
		},
		{
			name:    "non-integer index",
			index:   "abc",
			total:   "3",
			wantErr: true,
		},
		{
			name:    "non-integer total",
			index:   "0",
			total:   "xyz",
			wantErr: true,
		},
		{
			name:    "zero total",
			index:   "0",
			total:   "0",
			wantErr: true,
		},
		{
			name:    "negative index",
			index:   "-1",
			total:   "3",
			wantErr: true,
		},
		{
			name:    "index equals total",
			index:   "3",
			total:   "3",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("E2E_SHARD_INDEX", tc.index)
			t.Setenv("E2E_SHARD_TOTAL", tc.total)

			got, err := loadShardConfig()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil (config=%+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSelectShardPartitionsExhaustivelyAndEvenly(t *testing.T) {
	for _, n := range []int{0, 1, 2, 47, 51} {
		items := make([]string, n)
		for i := range n {
			items[i] = fmt.Sprintf("fixture-%03d", i)
		}

		for _, total := range []int{1, 2, 3, 4} {
			seen := make(map[string]int, n)
			minSize, maxSize := n+1, -1

			for idx := range total {
				got := selectShard(items, shardConfig{index: idx, total: total})
				if len(got) < minSize {
					minSize = len(got)
				}
				if len(got) > maxSize {
					maxSize = len(got)
				}
				for _, item := range got {
					seen[item]++
				}
			}

			if maxSize-minSize > 1 {
				t.Fatalf("n=%d total=%d: unbalanced shards (min=%d max=%d)", n, total, minSize, maxSize)
			}
			if len(seen) != n {
				t.Fatalf("n=%d total=%d: covered %d items, want %d", n, total, len(seen), n)
			}
			for _, item := range items {
				if seen[item] != 1 {
					t.Fatalf("n=%d total=%d: item %q seen %d times, want 1", n, total, item, seen[item])
				}
			}
		}
	}

	// Verify exact round-robin ordering for a small slice.
	got := selectShard([]string{"a", "b", "c", "d", "e"}, shardConfig{index: 1, total: 2})
	want := []string{"b", "d"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
