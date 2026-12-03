// File apd.go is a fixture that breaks rule r5 (apd outside pkg/decimal).

package report

import _ "github.com/cockroachdb/apd/v3"
