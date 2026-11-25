// File doc.go holds the package comment of detector.

// Package detector is pipeline stage 3 (detection): it defines the Detector interface and the registry, and each catalog area lives in its own subpackage (cpu, mem, conc, ioint, rt). Detectors receive a ProfileView and never read the runtime (PRJ-05 §2, ADR-0017); rules are specified in RFC-0004 to RFC-0008 and thresholds follow ADR-0013.
package detector
