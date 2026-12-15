package lua

import (
	_ "embed"

	"github.com/redis/go-redis/v9"
)

var (
	//go:embed load.lua
	load string
	//go:embed hold.lua
	hold string
)

var (
	Load = redis.NewScript(load)
	Hold = redis.NewScript(hold)
)
