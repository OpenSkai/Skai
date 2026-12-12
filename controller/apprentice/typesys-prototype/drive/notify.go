package drive

import (
	"fmt"
	"io"
	"skyra/typesys-prototype/act"
)

// TerminalNotifications streams one turn's human-only updates separately
// from program output. Wait for delivery before printing the final reply.
func TerminalNotifications(w io.Writer) (*act.Notifications, func()) {
	queue := make(chan act.Status, act.MaxNotifications)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ping := range queue {
			fmt.Fprintf(w, "[%s] %s", ping.Kind, ping.Text)
			if ping.Ref != "" {
				fmt.Fprint(w, " ", ping.Ref)
			}
			fmt.Fprintln(w)
		}
	}()
	notices := &act.Notifications{Emit: func(ping act.Status) { queue <- ping }}
	return notices, func() {
		close(queue)
		<-done
		if notices.Dropped > 0 {
			fmt.Fprintf(w, "[%d updates dropped]\n", notices.Dropped)
		}
	}
}
