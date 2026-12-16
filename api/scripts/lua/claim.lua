local pending_key = KEYS[1]
local leased_key = KEYS[2]
local attempts_key = KEYS[3]
local now = ARGV[1]
local leased_until = ARGV[2]

local id = redis.call('ZRANGEBYSCORE', leased_key, '-inf', now, 'LIMIT', 0, 1)[1]
if not id then
  id = redis.call('RPOP', pending_key)
end
if not id then
  return false
end
redis.call('ZADD', leased_key, leased_until, id)
return {id, redis.call('HINCRBY', attempts_key, id, 1)}
