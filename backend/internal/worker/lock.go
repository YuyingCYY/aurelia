package worker

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const releaseLockLua = `
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
else
	return 0
end
`

// DistributedLock prevents duplicate concurrent execution of a scheduled job across instances.
type DistributedLock struct {
	rdb   *redis.Client
	key   string
	token string
}

// AcquireLock attempts to acquire a Redis SETNX lock with TTL.
// Returns (lock, true, nil) if acquired, or (nil, false, nil) if another worker holds it.
func AcquireLock(ctx context.Context, rdb *redis.Client, jobName string, ttl time.Duration) (*DistributedLock, bool, error) {
	if rdb == nil {
		return &DistributedLock{}, true, nil
	}
	key := fmt.Sprintf("lock:job:%s", jobName)
	token := uuid.NewString()
	ok, err := rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, false, fmt.Errorf("acquire lock %s: %w", key, err)
	}
	if !ok {
		return nil, false, nil
	}
	return &DistributedLock{rdb: rdb, key: key, token: token}, true, nil
}

// Release frees the lock only if the caller still owns it.
func (l *DistributedLock) Release(ctx context.Context) {
	if l == nil || l.rdb == nil || l.key == "" {
		return
	}
	_ = l.rdb.Eval(ctx, releaseLockLua, []string{l.key}, l.token).Err()
}
