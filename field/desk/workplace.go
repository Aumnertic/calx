package main

type workplace struct {
	graph                               *trailGraph
	revealTrail                         string
	book                                almanac
	lastWritten                         string
	pointer                             Pt
	motion                              motion
	flyout                              string
	peek, hasWaiting                    bool
	forward                             []location
	flyBox                              box
	flyOffset                           int
	dragRow                             bool
	draggingFrom, contextCard, createIn string
	revealID                            string

	listed         map[string]bool
	layout         horizonLayout
	picked         []string
	chosen, anchor string
}

func (a *state) toggleList() {
	if a.work.listed == nil {
		a.work.listed = map[string]bool{}
	}
	name := a.v.Page + "/" + a.v.ID
	a.work.listed[name] = !a.work.listed[name]
	a.v.Scroll = 0
	a.v.Pan = Pt{}
	a.animate()
}
func (a *state) listed() bool { return a.work.listed[a.v.Page+"/"+a.v.ID] }
