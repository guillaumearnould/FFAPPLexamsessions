package main

import (
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
	"ffasessions/internal/watch"
)

var weekdays = [...]string{"dim.", "lun.", "mar.", "mer.", "jeu.", "ven.", "sam."}

func openingsMessage(centres []watch.Centre, open []ffa.Session) string {
	byCentre := map[string][]ffa.Session{}
	for _, s := range open {
		byCentre[s.CentreKey] = append(byCentre[s.CentreKey], s)
	}
	var b strings.Builder
	b.WriteString("<b>Places disponibles</b>\n")
	for _, c := range centres {
		sessions := byCentre[c.Key]
		if len(sessions) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n%s\n", describe(c))
		for _, s := range sessions {
			fmt.Fprintf(&b, "• %s à %s : %s, <a href=\"%s\">inscription</a>\n",
				formatDate(s.Date), s.Time, seats(s.Places), html.EscapeString(s.URL))
		}
	}
	return b.String()
}

// centresMessage also counts the sessions already open in added centres: they
// are known, so they would not trigger a notification.
func centresMessage(cfg *config.Config, centres []watch.Centre, sessions []ffa.Session, added map[string]bool, removed []string) string {
	available := map[string]int{}
	for _, s := range sessions {
		if s.Places > 0 && cfg.InRange(s.Date) {
			available[s.CentreKey]++
		}
	}
	var b strings.Builder
	b.WriteString("<b>Centres surveillés modifiés</b>\n")
	if len(added) > 0 {
		b.WriteString("\nAjoutés :\n")
		for _, c := range centres {
			if added[c.Key] {
				fmt.Fprintf(&b, "• %s, %s\n", describe(c), openSessions(available[c.Key]))
			}
		}
	}
	if len(removed) > 0 {
		b.WriteString("\nRetirés :\n")
		for _, name := range slices.Sorted(slices.Values(removed)) {
			fmt.Fprintf(&b, "• %s\n", html.EscapeString(name))
		}
	}
	return b.String()
}

func failureMessage(err error) string {
	return "<b>Surveillance FFA en erreur</b>\n" + html.EscapeString(err.Error()) +
		"\nPas de nouvelle alerte avant le retour à la normale."
}

func historyMessage(err error) string {
	return "<b>Historique des places perdu</b>\n" + html.EscapeString(err.Error()) +
		"\nLes relevés reprennent à zéro."
}

func recoveryMessage() string {
	return "<b>Surveillance FFA rétablie</b>"
}

func describe(c watch.Centre) string {
	s := "<b>" + html.EscapeString(c.Name) + "</b>"
	if c.City != "" {
		s += ", " + html.EscapeString(c.City)
	}
	if c.HasCoords {
		s += fmt.Sprintf(" (%.0f km)", c.DistanceKm)
	}
	return s
}

func formatDate(iso string) string {
	d, err := time.Parse(ffa.DateLayout, iso)
	if err != nil {
		return iso
	}
	return weekdays[d.Weekday()] + " " + d.Format("02/01/2006")
}

func seats(n int) string {
	if n == 1 {
		return "1 place"
	}
	return fmt.Sprintf("%d places", n)
}

func openSessions(n int) string {
	switch n {
	case 0:
		return "aucune session avec des places"
	case 1:
		return "1 session avec des places"
	}
	return fmt.Sprintf("%d sessions avec des places", n)
}
