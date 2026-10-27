package mapper

// HasExpansionRegister reports a known control port in the CPU expansion area.
func HasExpansionRegister(mapperID, address uint16) bool {
	if address < 0x4020 || address >= 0x6000 {
		return false
	}
	switch mapperID {
	case 79:
		return address&nina003ControlMask == nina003ControlBase
	case 111:
		return address&gtromControlMask == gtromControlBase
	default:
		return false
	}
}
