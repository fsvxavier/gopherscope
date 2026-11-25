// File profile.go is a fixture that breaks rule r4 (detector imports pprof/profile).

package cpu

import _ "github.com/google/pprof/profile"
