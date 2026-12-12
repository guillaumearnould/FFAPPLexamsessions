// Package ffa reads the exam sessions published by the FFA.
package ffa

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// DateLayout is the ISO layout used everywhere outside the FFA page.
const DateLayout = time.DateOnly

type Centre struct {
	// Key identifies the centre across runs: the FFA id, or the normalized
	// name when the page gives no id.
	Key       string
	Name      string
	City      string
	Dept      string
	Lat, Lon  float64
	HasCoords bool
}

type Session struct {
	CentreKey string
	Date      string
	Time      string
	Places    int
	URL       string
}

func (s Session) Key() string {
	return s.CentreKey + "|" + s.Date + "|" + s.Time
}

type Page struct {
	Centres  []Centre
	Sessions []Session
	Warnings []string
}

// Columns are located by header so that a reordering does not silently mix
// them up.
const (
	colDate   = "date"
	colTime   = "heure"
	colDept   = "département"
	colCentre = "centre"
	colPlaces = "nb. places restantes"
)

// Parse extracts centres and sessions. An unexpected structure is an error:
// it must never look like "no sessions left".
func Parse(r io.Reader) (*Page, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("HTML illisible : %w", err)
	}
	page := &Page{}
	if page.Centres, err = parseCentres(doc); err != nil {
		return nil, err
	}
	if err := page.parseSessions(doc); err != nil {
		return nil, err
	}
	return page, nil
}

func parseCentres(doc *html.Node) ([]Centre, error) {
	node := find(doc, func(n *html.Node) bool { return n.Data == "jsoncoordinates" })
	if node == nil {
		return nil, errors.New("élément jsoncoordinates introuvable")
	}
	var raw []struct {
		ID        int    `json:"id"`
		Name      string `json:"centre"`
		City      string `json:"Ville"`
		Dept      string `json:"dept"`
		Latitude  any    `json:"latitude"`
		Longitude any    `json:"longitude"`
	}
	if err := json.Unmarshal([]byte(text(node)), &raw); err != nil {
		return nil, fmt.Errorf("JSON des centres illisible : %w", err)
	}
	if len(raw) == 0 {
		return nil, errors.New("JSON des centres vide")
	}
	centres := make([]Centre, 0, len(raw))
	for _, c := range raw {
		centre := Centre{
			Key:  strconv.Itoa(c.ID),
			Name: collapse(c.Name),
			City: collapse(c.City),
			Dept: collapse(c.Dept),
		}
		lat, okLat := coordinate(c.Latitude, 90)
		lon, okLon := coordinate(c.Longitude, 180)
		if okLat && okLon && (lat != 0 || lon != 0) {
			centre.Lat, centre.Lon, centre.HasCoords = lat, lon, true
		}
		centres = append(centres, centre)
	}
	return centres, nil
}

func coordinate(v any, limit float64) (float64, bool) {
	s := strings.Replace(strings.TrimSpace(fmt.Sprint(v)), ",", ".", 1)
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && f >= -limit && f <= limit
}

func (p *Page) parseSessions(doc *html.Node) error {
	table := find(doc, func(n *html.Node) bool {
		return n.Data == "table" && find(n, func(n *html.Node) bool {
			return n.Data == "th" && Normalize(text(n)) == colPlaces
		}) != nil
	})
	if table == nil {
		return errors.New("tableau des sessions introuvable")
	}

	columns := map[string]int{}
	for i, th := range findAll(table, "th") {
		columns[Normalize(text(th))] = i
	}
	last := 0
	for _, name := range []string{colDate, colTime, colDept, colCentre, colPlaces} {
		i, ok := columns[name]
		if !ok {
			return fmt.Errorf("colonne %q introuvable", name)
		}
		last = max(last, i)
	}

	byID := map[string]int{}
	byName := map[string]int{}
	for i, c := range p.Centres {
		byID[c.Key] = i
		byName[Normalize(c.Name)] = i
	}
	seen := map[string]int{}
	rows, skipped := 0, 0

	for _, tr := range findAll(table, "tr") {
		cells := findAll(tr, "td")
		if len(cells) == 0 {
			continue
		}
		rows++
		if len(cells) <= last {
			skipped++
			p.Warnings = append(p.Warnings, fmt.Sprintf("ligne %d ignorée : %d colonnes", rows, len(cells)))
			continue
		}
		cell := func(name string) string { return collapse(text(cells[columns[name]])) }

		session, err := parseRow(cell(colDate), cell(colTime), cell(colPlaces))
		name := cell(colCentre)
		if err == nil && name == "" {
			err = errors.New("centre vide")
		}
		if err != nil {
			skipped++
			p.Warnings = append(p.Warnings, fmt.Sprintf("ligne %d ignorée : %v", rows, err))
			continue
		}

		id := strings.TrimSpace(attr(tr, "idcentre"))
		i, ok := byID[id]
		if !ok {
			i, ok = byName[Normalize(name)]
		}
		if !ok {
			key := id
			if key == "" {
				key = Normalize(name)
			}
			i = len(p.Centres)
			p.Centres = append(p.Centres, Centre{Key: key, Name: name, Dept: cell(colDept)})
			byID[key], byName[Normalize(name)] = i, i
		}

		session.CentreKey = p.Centres[i].Key
		session.URL = bookingURL(tr)
		if j, dup := seen[session.Key()]; dup {
			if p.Sessions[j].Places == 0 {
				p.Sessions[j].URL = session.URL
			}
			p.Sessions[j].Places += session.Places
			continue
		}
		seen[session.Key()] = len(p.Sessions)
		p.Sessions = append(p.Sessions, session)
	}

	if len(p.Sessions) == 0 {
		return errors.New("aucune session lisible dans le tableau")
	}
	// A few odd rows are tolerated, more than that means the format changed.
	if skipped*10 > rows {
		return fmt.Errorf("%d lignes illisibles sur %d", skipped, rows)
	}
	return nil
}

func parseRow(date, hour, places string) (Session, error) {
	day, err := time.Parse("02/01/2006", date)
	if err != nil {
		return Session{}, fmt.Errorf("date %q", date)
	}
	if _, err := time.Parse("15:04", hour); err != nil {
		return Session{}, fmt.Errorf("heure %q", hour)
	}
	n := 0
	if Normalize(places) != "complet" {
		if n, err = strconv.Atoi(places); err != nil || n < 0 {
			return Session{}, fmt.Errorf("places %q", places)
		}
	}
	return Session{Date: day.Format(DateLayout), Time: hour, Places: n}, nil
}

// bookingURL returns the row link, or the sessions page if the link is missing
// or points outside the FFA site.
func bookingURL(tr *html.Node) string {
	base, _ := url.Parse(PageURL)
	for _, a := range findAll(tr, "a") {
		u, err := base.Parse(attr(a, "href"))
		if err == nil && u.Scheme == "https" && u.Host == base.Host {
			return u.String()
		}
	}
	return PageURL
}

func find(n *html.Node, match func(*html.Node) bool) *html.Node {
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && match(d) {
			return d
		}
	}
	return nil
}

func findAll(n *html.Node, tag string) []*html.Node {
	var nodes []*html.Node
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && d.Data == tag {
			nodes = append(nodes, d)
		}
	}
	return nodes
}

func text(n *html.Node) string {
	var b strings.Builder
	for d := range n.Descendants() {
		if d.Type == html.TextNode {
			b.WriteString(d.Data)
		}
	}
	return b.String()
}

func attr(n *html.Node, key string) string {
	if i := slices.IndexFunc(n.Attr, func(a html.Attribute) bool { return a.Key == key }); i >= 0 {
		return n.Attr[i].Val
	}
	return ""
}

func collapse(s string) string { return strings.Join(strings.Fields(s), " ") }
