package lua

import (
	_ "embed"

	"github.com/redis/go-redis/v9"
)

//go:embed load.lua
var load string

var Load = redis.NewScript(load)
