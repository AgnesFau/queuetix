local pending_key = KEYS[1]
local seen_key = KEYS[2]
local id = ARGV[1]
local seen_ttl = ARGV[2]

if not redis.call('SET', seen_key, '1', 'NX', 'EX', seen_ttl) then
  return 0
end
redis.call('LPUSH', pending_key, id)
return 1
