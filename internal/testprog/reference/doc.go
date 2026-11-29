// File doc.go holds the package comment of the reference service.

// Package reference holds the healthy reference service of the calibration (BE-F4-006, PRJ-11). Its Run is the
// same in both versions, with no planted defect, and its tests check that no detector reports a high or critical
// problem on it under the default thresholds (PRJ-01 §6). It is a sample for the calibration only, not a model of
// every real service: PRJ-11 says so, and the threshold of a service is set with WithThresholds.
package reference
