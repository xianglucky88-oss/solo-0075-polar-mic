package measure

import (
	"encoding/binary"
	"math"
)

func EncodeWAV(rate int, mic, ref []float64) []byte {
	data := make([]byte, 44+4*len(mic))
	put := binary.LittleEndian
	copy(data, "RIFF")
	put.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	put.PutUint32(data[16:], 16)
	put.PutUint16(data[20:], 1)
	put.PutUint16(data[22:], 2)
	put.PutUint32(data[24:], uint32(rate))
	put.PutUint32(data[28:], uint32(4*rate))
	put.PutUint16(data[32:], 4)
	put.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	put.PutUint32(data[40:], uint32(len(data)-44))
	for i := range mic {
		put.PutUint16(data[44+i*4:], pcm(mic[i]))
		put.PutUint16(data[46+i*4:], pcm(ref[i]))
	}
	return data
}
func pcm(value float64) uint16 {
	return uint16(int16(max(-32768, min(32767, math.Round(value*32768)))))
}
