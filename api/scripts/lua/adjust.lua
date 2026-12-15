local stock_key = KEYS[1]
local operation_key = KEYS[2]
local delta = tonumber(ARGV[1])
local operation_ttl = ARGV[2]

if redis.call('EXISTS', operation_key) == 1 then
  return 'ok'
end
local stock = redis.call('GET', stock_key)
if not stock then
  return 'stock_missing'
end
if tonumber(stock) + delta < 0 then
  return 'below_held'
end
redis.call('INCRBY', stock_key, delta)
redis.call('SET', operation_key, '1', 'EX', operation_ttl)
return 'ok'
