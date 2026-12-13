package main

import (
	"fmt"
	"os"
	"skyra/typesys-prototype/experiment/capabilities"
)

func main() {
	h := capabilities.All()
	if len(os.Args) > 2 {
		fmt.Fprintln(os.Stderr, "usage: skyra-capabilities [--allow=ls,cat,...]")
		os.Exit(2)
	}
	if len(os.Args) == 2 {
		var err error
		h, err = capabilities.ParseAllow(os.Args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	fmt.Print(h.List())
}
