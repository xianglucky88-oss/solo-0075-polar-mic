package measure

import (
	"math"
	"math/cmplx"
)

func fft(values []complex128) {
	n := len(values)
	for i, j := 1, 0; i < n; i++ {
		k := n >> 1
		for ; j&k != 0; k >>= 1 {
			j ^= k
		}
		j ^= k
		if i < j {
			values[i], values[j] = values[j], values[i]
		}
	}
	for size := 2; size <= n; size *= 2 {
		root := cmplx.Rect(1, -2*math.Pi/float64(size))
		for block := 0; block < n; block += size {
			rot := complex(1, 0)
			for i := 0; i < size/2; i++ {
				a, b := block+i, block+i+size/2
				even, odd := values[a], rot*values[b]
				values[a], values[b] = even+odd, even-odd
				rot *= root
			}
		}
	}
}
