// File trace.go is a fixture that breaks rule r4 (analysis imports x/exp/trace).

package analysis

import _ "golang.org/x/exp/trace"
