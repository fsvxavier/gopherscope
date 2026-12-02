// File leak.go is the violating side of the fixture: an http.Client in a package of the live satellite outside its pkg/ wrapper, which
// r6 must reject.

package leak

import "net/http"

var client = &http.Client{}

var _ = client
