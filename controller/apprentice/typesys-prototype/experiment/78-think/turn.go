package think

import (
	"errors"
	"strings"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/node"
)

// Ask resumes the same model session with only the newly appended text.
type Ask func(system, delta string) (string, error)

// Turn drives one user turn. Only the driver calls the model and commits state.
// A provider failure ends the session because its last accepted input is unknown.
func (c *Core) Turn(user string, ask Ask, observe func(node.Exec) node.Observation) (string, error) {
	return c.TurnWithStatus(user, ask, observe, &act.Notifications{})
}

func (c *Core) TurnWithStatus(user string, ask Ask, observe func(node.Exec) node.Observation, notices *act.Notifications) (string, error) {
	if strings.TrimSpace(user) == "" {
		return "", errors.New("empty user message")
	}
	next, delta := c.userTurn(user)
	next.turn++
	*notices = act.Notifications{Turn: next.turn, Emit: notices.Emit}
	for i := 0; i < 16; i++ {
		raw, err := ask(next.System(), delta)
		if err != nil {
			return "", err
		}
		r, err := parse(raw)
		if err != nil {
			delta = err.Error() + "\n" + next.delta(next.frame.Next, nil)
			continue
		}
		if strings.TrimSpace(r.Message) != "" {
			*c = next
			return r.Message, nil
		}
		if i == 15 {
			break
		}
		next, delta = next.program(r.Program, observe, notices)
	}
	return "", errors.New("think turn exceeded 16 model replies")
}
