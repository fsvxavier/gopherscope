// File client.go is a fixture that breaks rule r6 (outbound http.Client outside cmd/gopherscope/pkg/httpclient).

package collector

import "net/http"

var client = &http.Client{}

var _ = client
