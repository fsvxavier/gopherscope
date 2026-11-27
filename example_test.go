// File example_test.go holds the godoc examples of the public API (PRJ-08 §7): each one compiles and runs under go test, and its
// Output comment is checked.

package gopherscope_test

import (
	"fmt"

	"github.com/fsvxavier/gopherscope"
)

// ExampleNew builds a Scope with the service name and the language of the text. New starts nothing: the session starts only in Run.
func ExampleNew() {
	s, err := gopherscope.New(gopherscope.WithService("checkout"), gopherscope.WithLang("en-US"))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(s != nil)
	// Output: true
}

// ExampleNew_invalidOption shows that an invalid option fails New early, with the option named in the error.
func ExampleNew_invalidOption() {
	_, err := gopherscope.New(gopherscope.WithLang("fr-FR"))
	fmt.Println(err != nil)
	// Output: true
}
