for i, key in ipairs(KEYS) do
  local current = redis.call('GET', key) or ''
  if current ~= ARGV[2 * i - 1] then
    return {'conflict', key}
  end
end
for i, key in ipairs(KEYS) do
  redis.call('SET', key, ARGV[2 * i])
end
return {'ok'}
