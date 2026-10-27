package m6502

import "github.com/retroenv/retrodisasm/internal/mapper"

// wideningKey keeps known roots separate when one bank maps all PRG ROM.
// A state merge must not turn these roots into guesses for other banks.
// Guessed paths and function analyses still use the normal merge.
func (ex *mappingExplorer) wideningKey(loc flowLocation) widenKey {
	key := widenKey{
		context:     loc.context,
		pc:          loc.pc,
		path:        loc.path,
		speculative: loc.speculative,
	}
	if loc.context == rootContext && !loc.speculative && ex.wholeProgramBank(loc.state) {
		key.physical = -1
		if _, known := ex.mem.ReadSnapshot(loc.state.WithoutGuesses(), loc.pc); known {
			key.physical = physicalOffset(ex.views.Mapping(loc.state), loc.pc)
		}
	}

	return key
}

// wholeProgramBank reports whether the same bank selectors control all PRG windows.
// Code in these banks has no fixed ROM window to share with another root.
func (ex *mappingExplorer) wholeProgramBank(state mapper.Snapshot) bool {
	state = ex.mem.Inherit(state, 0)
	depends := ex.mem.Depends(state, prgStartAddress)
	if depends == 0 {
		return false
	}
	for address := 0xa000; address <= 0xe000; address += windowSize {
		if ex.mem.Depends(state, uint16(address)) != depends {
			return false
		}
	}

	return true
}
