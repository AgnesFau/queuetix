local hold_key = KEYS[1]
local expiry_key = KEYS[2]
local order_id = ARGV[1]

redis.call('ZREM', expiry_key, order_id)

local hold = redis.call('HMGET', hold_key, 'event', 'user')
if not hold[1] then
  return 0
end

local pending_key = 'pending:' .. hold[1] .. ':' .. hold[2]
if redis.call('GET', pending_key) == order_id then
  redis.call('DEL', pending_key)
end
redis.call('DECR', 'holds_active:' .. hold[1])
redis.call('DEL', hold_key)
return 1
