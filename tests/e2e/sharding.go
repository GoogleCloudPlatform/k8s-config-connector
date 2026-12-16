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
	"os"
	"strconv"
)

type shardConfig struct {
	index int
	total int
}

// loadShardConfig parses optional E2E_SHARD_INDEX (0-based) and E2E_SHARD_TOTAL
// environment variables. When neither is set, sharding is disabled (total=1, index=0).
func loadShardConfig() (shardConfig, error) {
	indexStr := os.Getenv("E2E_SHARD_INDEX")
	totalStr := os.Getenv("E2E_SHARD_TOTAL")
	if indexStr == "" && totalStr == "" {
		return shardConfig{index: 0, total: 1}, nil
	}
	if indexStr == "" || totalStr == "" {
		return shardConfig{}, fmt.Errorf("E2E_SHARD_INDEX (%q) and E2E_SHARD_TOTAL (%q) must both be set when sharding is enabled", indexStr, totalStr)
	}
	index, err := strconv.Atoi(indexStr)
	if err != nil {
		return shardConfig{}, fmt.Errorf("invalid E2E_SHARD_INDEX %q: %w", indexStr, err)
	}
	total, err := strconv.Atoi(totalStr)
	if err != nil {
		return shardConfig{}, fmt.Errorf("invalid E2E_SHARD_TOTAL %q: %w", totalStr, err)
	}
	if total < 1 {
		return shardConfig{}, fmt.Errorf("E2E_SHARD_TOTAL must be >= 1, got %d", total)
	}
	if index < 0 || index >= total {
		return shardConfig{}, fmt.Errorf("E2E_SHARD_INDEX must be in [0, %d), got %d", total, index)
	}
	return shardConfig{index: index, total: total}, nil
}

func (s shardConfig) enabled() bool {
	return s.total > 1
}

// selectShard partitions items deterministically using round-robin assignment
// (i % total == index) so every shard receives within +/-1 of the same count.
func selectShard[T any](items []T, cfg shardConfig) []T {
	if !cfg.enabled() {
		return items
	}
	out := make([]T, 0, (len(items)+cfg.total-1)/cfg.total)
	for i, item := range items {
		if i%cfg.total == cfg.index {
			out = append(out, item)
		}
	}
	return out
}
