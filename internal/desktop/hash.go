package desktop

import "hash/maphash"

type maphashT struct{}

func (maphashT) sum(b []byte) uint64 { return maphash.Bytes(seed, b) }
