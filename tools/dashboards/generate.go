// File generate.go holds the go:generate directive that rebuilds the five area dashboards of examples/dashboards/dashboards (RFC-0017
// §5 R3). Run go generate ./tools/dashboards/... after a change to report/catalog/en-US.json or to integrations/otel/evidence_names.go.

package dashboards

//go:generate go run ./gen
