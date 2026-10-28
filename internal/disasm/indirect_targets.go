package disasm

// IsResolvedIndirectTarget reports a target whose physical mapping was known
// during bank exploration. Its source path can still be speculative.
func (dis *Disasm) IsResolvedIndirectTarget(address uint16) bool {
	return dis.indirectTargets.Contains(address)
}
