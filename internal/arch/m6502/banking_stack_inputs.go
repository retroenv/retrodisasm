package m6502

// requireReturnInputs requests the sources of two local RTS target bytes.
func (ex *mappingExplorer) requireReturnInputs(loc flowLocation, stack stackConstants) bool {
	if stack.depth < 2 {
		return false
	}
	var inputs valueInputs
	for _, value := range stack.values[stack.depth-2 : stack.depth] {
		inputs.add(value.from)
	}

	return ex.requireValueInputs(loc, inputs)
}
