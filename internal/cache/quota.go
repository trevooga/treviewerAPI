package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// quotaScript атомарно увеличивает счётчик фиксированного окна и возвращает
// новое значение и оставшееся время жизни окна в миллисекундах.
var quotaScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return {count, redis.call('PTTL', KEYS[1])}
`)

// Quota считает действия пользователей в Redis, чтобы лимиты переживали
// перезапуск API и были общими для нескольких экземпляров.
type Quota struct {
	redis *RedisClient
}

func NewQuota(r *RedisClient) *Quota {
	return &Quota{redis: r}
}

// Allow увеличивает счётчик key и сообщает, укладывается ли он в limit за window.
// Если лимит превышен, retryAfter — сколько осталось до конца окна.
func (q *Quota) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	res, err := quotaScript.Run(ctx, q.redis.client, []string{"quota:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, fmt.Errorf("quota %s: %w", key, err)
	}
	if len(res) != 2 {
		return false, 0, fmt.Errorf("quota %s: unexpected reply", key)
	}

	count, ttl := res[0], time.Duration(res[1])*time.Millisecond
	return count <= int64(limit), ttl, nil
}
