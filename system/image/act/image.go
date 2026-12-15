package act

import (
	_ "embed"
	"skyra/system/kernel/node"
)

//go:embed main.star
var source string

func Image() node.Image { return node.Pin(source) }
