local pending_key = KEYS[1]
local bought_key = KEYS[2]
local active_key = KEYS[3]
local hold_key = KEYS[4]
local expiry_key = KEYS[5]
local first_stock = 6

local order_id = ARGV[1]
local event_id = ARGV[2]
local user_id = ARGV[3]
local limit = tonumber(ARGV[4])
local expires_at = ARGV[5]
local first_item = 6

if redis.call('EXISTS', hold_key) == 1 then
  return {'ok'}
end

local pending = redis.call('GET', pending_key)
if pending then
  return {'order_pending', pending}
end

local items = {}
local total = 0
for i = first_stock, #KEYS do
  local arg = first_item + (i - first_stock) * 2
  local item = {stock = KEYS[i], category = ARGV[arg], quantity = tonumber(ARGV[arg + 1])}
  items[#items + 1] = item
  total = total + item.quantity
end

if tonumber(redis.call('GET', bought_key) or '0') + total > limit then
  return {'ticket_limit'}
end

for _, item in ipairs(items) do
  local stock = redis.call('GET', item.stock)
  if not stock then
    return {'stock_missing', item.category}
  end
  if tonumber(stock) < item.quantity then
    return {'sold_out', item.category}
  end
end

for _, item in ipairs(items) do
  redis.call('DECRBY', item.stock, item.quantity)
  redis.call('HSET', hold_key, 'item:' .. item.category, item.quantity)
end
redis.call('HSET', hold_key, 'event', event_id, 'user', user_id, 'expires_at', expires_at)
redis.call('ZADD', expiry_key, expires_at, order_id)
redis.call('INCRBY', bought_key, total)
redis.call('INCR', active_key)
redis.call('SET', pending_key, order_id)
return {'ok'}
