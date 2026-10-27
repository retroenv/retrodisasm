package m6502

// wideningKey keeps known roots in different physical banks separate.
// A state merge must not turn these roots into guesses for other banks.
// Guessed paths and function analyses still use the normal merge.
func (ex *mappingExplorer) wideningKey(loc flowLocation) widenKey {
	key := widenKey{
		context:     loc.context,
		pc:          loc.pc,
		path:        loc.path,
		speculative: loc.speculative,
	}
	if loc.context == rootContext && !loc.speculative {
		key.physical = -1
		if _, known := ex.mem.ReadSnapshot(loc.state.WithoutGuesses(), loc.pc); known {
			key.physical = physicalOffset(ex.views.Mapping(loc.state), loc.pc)
		}
	}

	return key
}
