package storage

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// QueueContacts is the Redis list that carries jobs from the API to the worker.
const QueueContacts = "queue:contacts"

// NewRedis opens a Redis client and verifies it with a ping.
func NewRedis(ctx context.Context, addr, password string, db int) (*redis.Client, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, err
	}
	return rdb, nil
}

// EnqueueJob appends a serialised job to the tail of the queue. RPUSH + BLPOP
// gives FIFO ordering, which reads more naturally than the LPUSH/BRPOP stack.
func EnqueueJob(ctx context.Context, rdb *redis.Client, payload []byte) error {
	return rdb.RPush(ctx, QueueContacts, payload).Err()
}

// DequeueJob blocks for up to timeout waiting for the next job. A nil slice
// with a nil error means the timeout elapsed with nothing to do.
func DequeueJob(ctx context.Context, rdb *redis.Client, timeout time.Duration) ([]byte, error) {
	res, err := rdb.BLPop(ctx, timeout, QueueContacts).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// BLPop returns [key, value]; we only want the value.
	return []byte(res[1]), nil
}
