// File leak.go imports the Postgres driver outside the pkg/ wrapper of the live module, which r6 must reject even though the module is
// a satellite and not the root (ADR-0022 item 12).

package leak

import _ "github.com/jackc/pgx/v5/stdlib"
