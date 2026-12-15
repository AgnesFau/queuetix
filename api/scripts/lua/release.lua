local hold_key = KEYS[1]
local expiry_key = KEYS[2]
local order_id = ARGV[1]

redis.call('ZREM', expiry_key, order_id)

local fields = redis.call('HGETALL', hold_key)
if #fields == 0 then
  return 0
end

local hold = {}
local items = {}
for i = 1, #fields, 2 do
  local category = string.match(fields[i], '^item:(.+)$')
  if category then
    items[category] = tonumber(fields[i + 1])
  else
    hold[fields[i]] = fields[i + 1]
  end
end

local total = 0
for category, quantity in pairs(items) do
  redis.call('INCRBY', 'stock:' .. hold.event .. ':' .. category, quantity)
  total = total + quantity
end

local owner = hold.event .. ':' .. hold.user
if redis.call('DECRBY', 'bought:' .. owner, total) <= 0 then
  redis.call('DEL', 'bought:' .. owner)
end
if redis.call('GET', 'pending:' .. owner) == order_id then
  redis.call('DEL', 'pending:' .. owner)
end
redis.call('DECR', 'holds_active:' .. hold.event)
redis.call('DEL', hold_key)
return 1
