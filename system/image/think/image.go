package think

import (
	_ "embed"
	"skai/system/kernel/node"
)

//go:embed turn.star
var turn string

//go:embed main.star
var source string

func Image() node.Image { return node.Pin(turn + source) }

// Conversation keeps one evaluator across host messages. An empty message
// closes the conversation. The host receives replies separately from status.
func Conversation() node.Image { return node.Pin(turn + conversation) }

//go:embed conversation.star
var conversation string

//go:embed pencils.star
var pencils string

// Pencils accepts Studio's journaled input packets and emits positioned replies.
func Pencils() node.Image { return node.Pin(turn + pencils) }
