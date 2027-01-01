package platform

// ReserveMemory reserves size bytes of address space for a linear memory, with no
// access and no pages committed. size must be a multiple of the OS page size. The
// returned slice spans the whole reservation; only its committed parts may be touched.
func ReserveMemory(size int) ([]byte, error) {
	if size <= 0 {
		return nil, ErrZeroSize
	}
	return reserveMemory(size)
}

// CommitMemory makes region, a page-aligned part of a reservation, readable and
// writable. Pages committed for the first time, or again after DecommitMemory, read as
// zero.
func CommitMemory(region []byte) error {
	if len(region) == 0 {
		return nil
	}
	return commitMemory(region)
}

// DecommitMemory returns the pages of region, a page-aligned committed part of a
// reservation, to the OS and makes them inaccessible again.
func DecommitMemory(region []byte) error {
	if len(region) == 0 {
		return nil
	}
	return decommitMemory(region)
}

// ReleaseMemory releases a whole reservation made by ReserveMemory.
func ReleaseMemory(reservation []byte) error {
	if len(reservation) == 0 {
		return nil
	}
	return releaseMemory(reservation)
}
