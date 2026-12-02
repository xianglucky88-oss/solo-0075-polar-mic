package main

import (
	"fmt"
	"os"

	"local/polar-mic/internal/product"
	"local/polar-mic/internal/webkit"
)

func main() {
	if err := webkit.Run(os.Args[1:], product.Routes()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
