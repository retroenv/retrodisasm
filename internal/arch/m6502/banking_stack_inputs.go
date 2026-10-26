package m6502

// requireReturnInputs requests the registers that supply two local RTS bytes.
func (ex *mappingExplorer) requireReturnInputs(loc flowLocation, stack stackConstants) bool {
	if loc.context == rootContext || stack.depth < 2 {
		return false
	}
	var inputs dependency
	for _, value := range stack.values[stack.depth-2 : stack.depth] {
		if value.from != noEntry {
			inputs |= cpuDependency(value.from)
		}
	}

	if inputs == 0 {
		return false
	}

	ex.depend(loc.context, inputs)

	return true
}
