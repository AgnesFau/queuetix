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
	//go:embed release.lua
	release string
	//go:embed adjust.lua
	adjust string
	//go:embed commit.lua
	commit string
	//go:embed enqueue.lua
	enqueue string
	//go:embed claim.lua
	claim string
	//go:embed join.lua
	join string
	//go:embed admit.lua
	admit string
	//go:embed resync.lua
	resync string
)

var (
	Load    = redis.NewScript(load)
	Hold    = redis.NewScript(hold)
	Release = redis.NewScript(release)
	Adjust  = redis.NewScript(adjust)
	Commit  = redis.NewScript(commit)
	Enqueue = redis.NewScript(enqueue)
	Claim   = redis.NewScript(claim)
	Join    = redis.NewScript(join)
	Admit   = redis.NewScript(admit)
	Resync  = redis.NewScript(resync)
)
