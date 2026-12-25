package piv

// Apple's PC/SC: DWORD, LONG and the handles are 32 bits.
type (
	dword  = uint32
	handle = int32
	rcode  = int32
)

const pcscLibrary = "/System/Library/Frameworks/PCSC.framework/PCSC"
