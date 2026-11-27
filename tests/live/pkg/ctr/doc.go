// File doc.go holds the package comment of pkg/ctr, the harness of the live tests.

// Package ctr starts the containers of the live tests once per package and decides, from the start, whether the tests skip or fail
// (ADR-0022 items 7 and 8). It is the only place of the live module that calls testcontainers-go to start containers.
package ctr
