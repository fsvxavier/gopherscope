// File fixture.go is a fixture that breaks rule r1 (external dependency in the root module).

package fixture

import _ "github.com/pkg/errors"
