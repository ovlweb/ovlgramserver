package main

import (
	"fmt"
	"os"
	"telesrv/internal/botvm"
)

func main() {
	c := botvm.Detect("data/botvm")
	fmt.Printf("Backend %s, Python %t, Node.js %t\n", c.Backend, c.Python, c.Node)
	if c.Backend != "native" || !c.Python || !c.Node {
		os.Exit(1)
	}
}
