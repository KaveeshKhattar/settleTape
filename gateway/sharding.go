package main

import (
	"fmt"
	"hash/fnv"
)

// Shard represents a ledger shard in the cluster
type Shard struct {
	ID   string `json:"id"`
	Host string `json:"host"`
	Port string `json:"port"`
}

func (s *Shard) URL() string {
	return fmt.Sprintf("http://%s:%s", s.Host, s.Port)
}

// ShardRouter handles routing requests to the appropriate shard
type ShardRouter struct {
	shards []Shard
	count  int
}

// NewShardRouter creates a new shard router
func NewShardRouter(shards []Shard) *ShardRouter {
	return &ShardRouter{
		shards: shards,
		count:  len(shards),
	}
}

// GetShardForAccount determines which shard owns an account using modulo hashing
// This is a simplification of consistent hashing for Layer 2
func (r *ShardRouter) GetShardForAccount(accountID string) (*Shard, error) {
	if r.count == 0 {
		return nil, fmt.Errorf("no shards available")
	}

	// Use FNV hash for deterministic distribution
	hash := fnv.New32a()
	hash.Write([]byte(accountID))
	hashValue := hash.Sum32()

	// Modulo to determine shard index
	shardIndex := int(hashValue) % r.count

	return &r.shards[shardIndex], nil
}

// GetShardByID returns a shard by its ID
func (r *ShardRouter) GetShardByID(shardID string) (*Shard, error) {
	for _, shard := range r.shards {
		if shard.ID == shardID {
			return &shard, nil
		}
	}
	return nil, fmt.Errorf("shard not found: %s", shardID)
}

// GetAllShards returns all registered shards
func (r *ShardRouter) GetAllShards() []Shard {
	return r.shards
}

// AreAccountsOnSameShard checks if multiple accounts are on the same shard
func (r *ShardRouter) AreAccountsOnSameShard(accountIDs []string) (bool, error) {
	if len(accountIDs) == 0 {
		return true, nil
	}

	if r.count == 0 {
		return false, fmt.Errorf("no shards available")
	}

	// Get the shard for the first account
	firstShard, err := r.GetShardForAccount(accountIDs[0])
	if err != nil {
		return false, err
	}

	// Check if all other accounts are on the same shard
	for _, accountID := range accountIDs[1:] {
		shard, err := r.GetShardForAccount(accountID)
		if err != nil {
			return false, err
		}
		if shard.ID != firstShard.ID {
			return false, nil
		}
	}

	return true, nil
}
