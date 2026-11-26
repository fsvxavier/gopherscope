// File fixture_test.go is a fixture that breaks rule r5 (banned decimal library in a test file).

package fixture

import _ "github.com/shopspring/decimal"
