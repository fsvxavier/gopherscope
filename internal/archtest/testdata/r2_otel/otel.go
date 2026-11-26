// File otel.go is a fixture that breaks rule r2 (OpenTelemetry in the root module).

package fixture

import _ "go.opentelemetry.io/otel"
