// File sql.go is a fixture that breaks rule r6 (database/sql outside pkg/).

package report

import _ "database/sql"
