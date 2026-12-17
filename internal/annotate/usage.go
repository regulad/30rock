package annotate

// usage is what the annotator counts as it works.
type usage struct {
	spectateFailures       int
	syncs                  int
	tps                    float64
	annotated              map[int]bool
	written, writeFailures int
	panicked               bool
}

// Usage is what an annotator counted, for its usage statistic (AGENTS.md, "Diagnostics"): nothing
// of the match's or the operator's but counts.
type Usage struct {
	// Spectated is whether spectating gave the broadcast's URL, SpectateFailures how many times
	// it failed, and Ended whether the broadcast ended.
	Spectated        bool
	SpectateFailures int
	Ended            bool
	// Syncs is how many times the relay's /sync answered, and TPS the broadcast's ticks a second.
	Syncs int
	TPS   float64
	// Opens and Rows are, for each query, in the order match's queries are run, how many streams
	// opened and how many rows they gave, repeats included.
	Opens []int
	Rows  []int64
	// Annotated is how many of Replay's events the rows covered, Written how many annotations
	// Replay took, never Pending, and WriteFailures how many writes failed.
	Annotated, Written, WriteFailures int
	// Panicked is whether a panic stopped any of the annotator's work.
	Panicked bool
}

func (a *Annotator) usageLocked() Usage {
	u := Usage{
		Spectated:        a.broadcast != "",
		SpectateFailures: a.usage.spectateFailures,
		Syncs:            a.usage.syncs,
		TPS:              a.usage.tps,
		Annotated:        len(a.usage.annotated),
		Written:          a.usage.written,
		WriteFailures:    a.usage.writeFailures,
		Panicked:         a.usage.panicked,
	}
	for _, s := range a.streams {
		st := s.Status()
		u.Opens = append(u.Opens, st.Opens)
		u.Rows = append(u.Rows, st.Rows)
		u.Ended = u.Ended || st.Ended
	}
	return u
}
