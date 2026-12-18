local queue_key = KEYS[1]
local clock_key = KEYS[2]
local state_key = KEYS[3]
local active_key = KEYS[4]
local first_stock = 5

local event_id = ARGV[1]
local now = tonumber(ARGV[2])
local rate = tonumber(ARGV[3])
local admission_ttl = ARGV[4]
local max_backlog = tonumber(ARGV[5])
local clock_ttl = ARGV[6]
local first_token = 7

local stock = 0
for i = first_stock, #KEYS do
  local left = redis.call('GET', KEYS[i])
  if not left then
    return redis.error_reply('STOCKMISSING ' .. KEYS[i] .. ' does not exist')
  end
  stock = stock + tonumber(left)
end
local state = 'OPEN'
if stock <= 0 then
  local active = tonumber(redis.call('GET', active_key) or '0')
  state = active > 0 and 'PAUSED' or 'SOLD_OUT'
end
redis.call('SET', state_key, state)
if state == 'SOLD_OUT' then
  redis.call('UNLINK', queue_key)
end
if state ~= 'OPEN' then
  return 0
end

local last = redis.call('GET', clock_key)
if not last then
  redis.call('SET', clock_key, now, 'PX', clock_ttl)
  return 0
end
last = math.max(tonumber(last), now - max_backlog)
local allowed = math.floor((now - last) * rate / 1000)
if allowed < 1 then
  return 0
end
redis.call('SET', clock_key, string.format('%.3f', last + allowed * 1000 / rate), 'PX', clock_ttl)

local count = math.min(allowed, #ARGV - first_token + 1)
if count < 1 then
  return 0
end
local popped = redis.call('ZPOPMIN', queue_key, count)
for i = 1, #popped, 2 do
  local token = ARGV[first_token + (i - 1) / 2]
  redis.call('SET', 'admitted:' .. event_id .. ':' .. popped[i], token, 'PX', admission_ttl)
end
return #popped / 2
