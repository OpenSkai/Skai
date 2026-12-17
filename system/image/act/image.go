package act

import (
	_ "embed"
	"skai/system/kernel/node"
)

//go:embed main.star
var source string

func Image() node.Image { return node.Pin(source) }
