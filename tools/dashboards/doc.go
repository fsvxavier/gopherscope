// File doc.go declares the package of the static checks of the local observability stack (BE-F5-003, RFC-0017 §9 T6 and T7).

// Package dashboards checks the local observability stack of examples/dashboards (RFC-0017 §4.4, §7, §9 T6 and T7).
// The package holds only tests, with the standard library: they read compose.yaml and the files next to it as plain text,
// without starting any container. The static check of the dashboards (T1 to T5) comes with BE-F5-006.
package dashboards
