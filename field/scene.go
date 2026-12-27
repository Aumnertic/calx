package main

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

type Pt struct{ X, Y float32 }

func (p Pt) add(d Pt) Pt      { return Pt{p.X + d.X, p.Y + d.Y} }
func (p Pt) sub(d Pt) Pt      { return Pt{p.X - d.X, p.Y - d.Y} }
func (p Pt) mul(k float32) Pt { return Pt{p.X * k, p.Y * k} }
func (p Pt) length() float32  { return float32(math.Hypot(float64(p.X), float64(p.Y))) }

type Camera struct {
	Center Pt
	Zoom   float32
}

func (c Camera) screen(p, mid Pt) Pt { return p.sub(c.Center).mul(c.Zoom).add(mid) }
func (c Camera) world(p, mid Pt) Pt  { return p.sub(mid).mul(1 / c.Zoom).add(c.Center) }
func (c *Camera) zoomAt(scale float32, p, mid Pt) {
	old := c.world(p, mid)
	c.Zoom = max(.18, min(c.Zoom*scale, 2.5))
	c.Center = c.Center.add(old.sub(c.world(p, mid)))
}

const hub = "@week"

type Node struct {
	Entry
	P      Pt
	W, H   float32
	Small  bool
	Count  int
	Reason string
}
type Wire struct {
	Left, Right, Label string
	Ghost              bool
}
type Scene struct {
	Nodes []Node
	Wires []Wire
}

func (s *Scene) find(id string) *Node {
	for i := range s.Nodes {
		if s.Nodes[i].ID == id {
			return &s.Nodes[i]
		}
	}
	return nil
}
func (s Scene) fit(size Pt) Camera {
	if len(s.Nodes) == 0 {
		return Camera{Zoom: 1}
	}
	low, high := Pt{1e9, 1e9}, Pt{-1e9, -1e9}
	for _, n := range s.Nodes {
		low.X = min(low.X, n.P.X-n.W/2)
		low.Y = min(low.Y, n.P.Y-n.H/2)
		high.X = max(high.X, n.P.X+n.W/2)
		high.Y = max(high.Y, n.P.Y+n.H/2)
	}
	return Camera{low.add(high).mul(.5), min(1.2, max(.18, min((size.X-98)/(high.X-low.X), (size.Y-185)/(high.Y-low.Y))))}
}
func homeCamera(size Pt) Camera {
	z := min((size.X-90)/1140, (size.Y-185)/668)
	if size.X < 650 {
		z = (size.X - 46) / 350
	}
	return Camera{Zoom: min(1.15, max(.60, z))}
}

type Lens struct {
	Mode, ID string
	Page     int
}
type Viewpoint struct {
	Lens     Lens
	Cam      Camera
	Selected string
}

func (f *Field) node(e Entry, p Pt, today time.Time) Node {
	n := Node{Entry: e, P: p, W: 276, H: 174, Reason: f.reason(e, today)}
	for _, l := range f.Board.Links {
		if !l.Proposed && (l.To == e.ID || l.From == e.ID) {
			n.Count++
		}
	}
	if e.Kind == "week" {
		n.W = 350
		n.H = 276
	}
	if e.Kind == "idea" {
		n.W = 260
		n.H = 186
	}
	if e.Kind == "activity" || e.Kind == "event" || e.Kind == "todo" {
		n.H = 139
	}
	return n
}
func (f *Field) weekCard(t, today time.Time) Entry {
	title := "本周展望"
	if d := daysBetween(monday(today), monday(t)); d != 0 {
		title = t.Format("1 月 2 日") + " · 周展望"
		if d == 7 {
			title = "下周展望"
		}
		if d == -7 {
			title = "上周展望"
		}
	}
	return Entry{ID: hub, Title: title, Note: f.Board.Periods[weekKey(t)].Outlook, Kind: "week", Tone: "iris", At: day(t)}
}
func (f *Field) home(t, today time.Time) Scene {
	var s Scene
	ids := f.weekIDs(t)
	done := map[string]bool{}
	centre := f.node(f.weekCard(t, today), Pt{0, -8}, today)
	centre.Count = len(ids)
	s.Nodes = append(s.Nodes, centre)
	put := func(id string, p Pt, small bool, label string) {
		e := f.entry(id)
		if e == nil || done[id] || e.Status != "" {
			return
		}
		n := f.node(*e, p, today)
		if small {
			n.Small = true
			n.W = 244
			n.H = 72
			if e.Kind == "activity" {
				n.W = 304
			}
		}
		s.Nodes = append(s.Nodes, n)
		if label != "" {
			s.Wires = append(s.Wires, Wire{hub, id, label, false})
		}
		done[id] = true
	}
	// Reserve the same places for the week's active lines. The example has
	// authored positions, while an imported journal can have any number of lines.
	if f.Source == "示例画布" && weekKey(t) == weekKey(today) {
		put("mini", Pt{-394, -144}, false, "写入路径")
		put("os", Pt{-402, 141}, false, "")
		put("sensitivity", Pt{387, -137}, false, "想写下来")
		put("guide", Pt{401, 139}, false, "社区")
		put("exchange", Pt{0, 233}, true, "")
		put("guard", Pt{-43, -245}, true, "")
		put("blog", Pt{308, -284}, true, "")
		put("catalog", Pt{326, 280}, true, "")
		put("rust", Pt{-439, -285}, true, "")
		put("course", Pt{-360, 281}, true, "")
	} else {
		slots := []Pt{{-396, -151}, {391, -146}, {-407, 145}, {402, 147}, {0, 246}, {0, -242}}
		candidates := append([]string{}, f.waiting(today)...)
		for _, id := range ids {
			for _, a := range f.adjacent(id) {
				if !a.Suggested && f.entry(a.ID).Kind == "track" {
					candidates = append(candidates, a.ID)
				}
			}
		}
		candidates = append(candidates, ids...)
		candidates = append(candidates, f.Board.Pins...)
		for _, id := range candidates {
			if _, placed := f.Placed[id]; placed {
				continue
			}
			if len(done) == len(slots) {
				break
			}
			put(id, slots[len(done)], len(done) >= 4, "")
		}
	}
	// Newly captured or intentionally moved sheets survive a change of date.
	// Other sheets are filed farther out on stable lanes, reachable by zoom or search.
	outer := 0
	for _, e := range f.Board.Entries {
		if done[e.ID] || e.Status != "" {
			continue
		}
		x := float32(910 + 345*(outer/10))
		if outer%2 == 0 {
			x = -x
		}
		y := float32((outer/2%5)-2) * 244
		put(e.ID, Pt{x, y}, false, "")
		if _, moved := f.Placed[e.ID]; !moved {
			outer++
		}
	}
	for i := range s.Nodes {
		n := &s.Nodes[i]
		if p, ok := f.Placed[n.ID]; ok {
			n.P = p
		}
	}
	for _, l := range f.Board.Links {
		a, b := s.find(l.From), s.find(l.To)
		if a == nil || b == nil {
			continue
		}
		if a.P.sub(b.P).length() < 515 || l.By == "我" {
			s.Wires = append(s.Wires, Wire{l.From, l.To, "", l.Proposed})
		}
	}
	return s
}

const fanPage = 6

func (f *Field) near(lens Lens, today time.Time) ([]Adj, Entry) {
	var adj []Adj
	center := Entry{ID: "@" + lens.Mode, Kind: "track", Tone: "iris"}
	switch lens.Mode {
	case "review":
		center.Title = "需要回看"
		center.Note = "决定下一步，或选个时间再来看看。"
		for _, id := range f.waiting(today) {
			adj = append(adj, Adj{ID: id, Label: f.reason(*f.entry(id), today)})
		}
	case "tray":
		center.Title = "暂存"
		center.Note = "把这些记录放在一起看，随时取出。"
		for _, id := range f.Tray {
			if f.entry(id) != nil {
				adj = append(adj, Adj{ID: id})
			}
		}
	case "focus":
		if e := f.entry(lens.ID); e != nil {
			center = *e
			adj = f.adjacent(e.ID)
		}
	}
	if lens.Mode != "focus" {
		center.Next = fmt.Sprintf("%d 条记录", len(adj))
	}
	return adj, center
}
func (f *Field) scene(lens Lens, t, today time.Time) Scene {
	if lens.Mode == "" {
		return f.home(t, today)
	}
	adj, c := f.near(lens, today)
	center := f.node(c, Pt{}, today)
	center.W = 334
	center.H = 207
	s := Scene{Nodes: []Node{center}}
	slots := []Pt{{-395, -142}, {392, -140}, {-395, 139}, {395, 145}, {0, -250}, {0, 250}}
	ids := []string{}
	for _, a := range adj {
		if !slices.Contains(ids, a.ID) {
			ids = append(ids, a.ID)
		}
	}
	start := min(max(0, len(ids)-1)/fanPage, lens.Page) * fanPage
	for i, id := range ids[start:min(len(ids), start+fanPage)] {
		n := f.node(*f.entry(id), slots[i], today)
		if i >= 4 {
			n.Small = true
			n.W = 257
			n.H = 83
		}
		s.Nodes = append(s.Nodes, n)
		for _, a := range adj {
			if a.ID == id {
				s.Wires = append(s.Wires, Wire{c.ID, n.ID, a.Label, a.Suggested})
				break
			}
		}
	}
	return s
}
func (f *Field) search(q string) []Entry {
	q = strings.ToLower(strings.TrimSpace(q))
	var found []Entry
	for _, e := range f.Board.Entries {
		if strings.Contains(strings.ToLower(e.Title+" "+e.Note+" "+e.Next+" "+names[e.Kind]), q) {
			found = append(found, e)
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		exactI, exactJ := strings.EqualFold(found[i].Title, q), strings.EqualFold(found[j].Title, q)
		if exactI != exactJ {
			return exactI
		}
		a, b := strings.Contains(strings.ToLower(found[i].Title), q), strings.Contains(strings.ToLower(found[j].Title), q)
		if a != b {
			return a
		}
		return found[i].At > found[j].At
	})
	return found
}
