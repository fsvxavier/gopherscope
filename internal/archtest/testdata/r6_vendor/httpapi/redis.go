// File redis.go is a fixture that breaks rule r6 (cache driver outside pkg/).

package httpapi

import _ "github.com/redis/go-redis/v9"
