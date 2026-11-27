// File example_test.go holds the godoc examples of the public API (PRJ-08 §7): each one compiles and runs under go test, and its
// Output comment is checked. They live in the package itself: an external test package would be an import of the module that the
// architecture test refuses (ADR-0017 §9).

package gopherscope

import (
	"fmt"
	"net/http"
	"net/http/httptest"
)

// ExampleNew builds a Scope with the service name and the language of the text. New starts nothing: the session starts only in Run.
func ExampleNew() {
	s, err := New(WithService("checkout"), WithLang("en-US"))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(s != nil)
	// Output: true
}

// ExampleNew_invalidOption shows that an invalid option fails New early, with the option named in the error.
func ExampleNew_invalidOption() {
	_, err := New(WithLang("fr-FR"))
	fmt.Println(err != nil)
	// Output: true
}

// ExampleScope_Handler shows that the handler is closed until an authorizer is configured (ADR-0011): a request to a route gets 403.
func ExampleScope_Handler() {
	s, err := New()
	if err != nil {
		fmt.Println(err)
		return
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/sessions", nil))
	fmt.Println(rec.Code)
	// Output: 403
}
