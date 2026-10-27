package mapper

// HasExpansionRegister reports a known control port in the CPU expansion area.
func HasExpansionRegister(mapperID, address uint16) bool {
	if address < 0x4020 || address >= 0x6000 {
		return false
	}
	switch mapperID {
	case 79:
		return address&0xe100 == 0x4100
	case 111:
		return gtromRegister(address)
	default:
		return false
	}
}
