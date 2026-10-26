package m6502

func (ex *mappingExplorer) requireReadBanks(work flowWork, ins flowInstruction) bool {
	depends := ex.readDepends(work.location.state, ins, work.registers)
	if depends == 0 {
		return false
	}
	if !ex.requireMapperInputs(work.location, depends) {
		ex.suspend(work, depends)
	}

	return true
}

// requireMapperInputs separates callers whose banks contain different code
// or ROM data. Each function result must use the banks of its caller.
func (ex *mappingExplorer) requireMapperInputs(loc flowLocation, registers uint8) bool {
	if loc.context == rootContext {
		return false
	}
	entry := ex.summaries[loc.context].entry
	missing := mapperDependency(registers) &^ ex.needs[entry]
	if missing == 0 {
		return false
	}
	ex.depend(loc.context, missing)

	return true
}
