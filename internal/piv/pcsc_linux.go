package piv

// pcsc-lite: DWORD, LONG and the handles are longs.
type (
	dword  = uint
	handle = int
	rcode  = int
)

const pcscLibrary = "libpcsclite.so.1"
