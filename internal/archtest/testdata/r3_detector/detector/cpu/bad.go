// File bad.go is a fixture that breaks rule r3 (detector imports collector).

package cpu

import _ "github.com/fsvxavier/gopherscope/collector"
