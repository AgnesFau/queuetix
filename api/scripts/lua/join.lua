local queue_key = KEYS[1]
local admitted_key = KEYS[2]
local score = ARGV[1]
local user_id = ARGV[2]

if redis.call('EXISTS', admitted_key) == 0 then
  redis.call('ZADD', queue_key, 'NX', score, user_id)
end
return 'ok'
