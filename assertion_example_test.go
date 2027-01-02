package oops_test

import (
	"fmt"
	"log"
	"strings"

	"github.com/samber/oops"
)

func ExampleOopsErrorBuilder_Assertf() {
	pending := -1
	check := oops.With("pending", pending)
	err := oops.Recover(func() {
		check.Assertf(pending >= 0, "negative queue size")
	})
	if err != nil {
		fmt.Println(err.Error())

		// Capture the verbose log to check the context without printing the stack trace.
		var buf strings.Builder
		log.New(&buf, "", 0).Printf("%+v", err)
		fmt.Println("logged pending count:", strings.Contains(buf.String(), "pending: -1"))
	}
	// Output:
	// negative queue size
	// logged pending count: true
}
