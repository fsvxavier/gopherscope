// File doc.go declares the package of the static checks of the local observability stack and of its dashboards (BE-F5-003 and BE-F5-006,
// RFC-0017 §9 T1 to T8).

// Package dashboards checks the local observability stack and the dashboards of examples/dashboards (RFC-0017 §4.4, §5, §7, §9).
// The checks read the files as plain text and JSON with the standard library, without starting any container: stack_test.go reads
// compose.yaml, dashboards_test.go reads the JSON of the dashboards, and names.go derives the names they may cite from
// integrations/otel (RFC-0017 §4.2), the only non-test file of the package.
package dashboards
