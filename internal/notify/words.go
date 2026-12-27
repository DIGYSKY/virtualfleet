package notify

import "fmt"

// phrases are what the messages say around the alerts.
type phrases struct {
	test, testText, ended, open string
	alerts, more                func(int) string
}

var languages = map[Language]phrases{
	English: {
		test: "Test message", testText: "VirtualFleet can write here. The alerts will come the same way.",
		ended: "Ended: ", open: "Open VirtualFleet: ",
		alerts: func(n int) string { return fmt.Sprintf("%d alerts", n) },
		more:   func(n int) string { return fmt.Sprintf("And %d more.", n) },
	},
	French: {
		test: "Message d'essai", testText: "VirtualFleet peut écrire ici. Les alertes arriveront de la même façon.",
		ended: "Terminé : ", open: "Ouvrir VirtualFleet : ",
		alerts: func(n int) string { return fmt.Sprintf("%d alertes", n) },
		more: func(n int) string {
			if n == 1 {
				return "Et une autre."
			}
			return fmt.Sprintf("Et %d autres.", n)
		},
	},
}

func (m Message) words() phrases {
	if w, ok := languages[m.Language]; ok {
		return w
	}
	return languages[English]
}

func (i Item) headline(w phrases) string {
	if i.Event == Ended {
		return w.ended + i.Title
	}
	return i.Title
}

// subject sums a message up in one line.
func (m Message) subject() string {
	w := m.words()
	switch {
	case m.Test:
		return w.test
	case len(m.Alerts) == 1:
		return m.Alerts[0].headline(w)
	default:
		return w.alerts(len(m.Alerts))
	}
}
