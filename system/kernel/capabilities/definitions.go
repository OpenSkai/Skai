package capabilities

import (
	"skyra/system/kernel/catalog"
	"slices"
)

type Executable = catalog.Executable

const (
	SetsDirectory        = catalog.SetsDirectory
	AdvancesConversation = catalog.AdvancesConversation
	Repeat               = catalog.Repeat
	Witness              = catalog.Witness
	Unknowable           = catalog.Unknowable
)

func Definition(name string) Executable {
	d := catalog.Definition(name)
	op, _ := Lookup(name)
	d.Mutates = slices.ContainsFunc(op.Rights, Mutates)
	return d
}
