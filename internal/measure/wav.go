package measure

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func DecodeWAV(data []byte) (Recording, error) {
	var record Recording
	if len(data) < 12 || !bytes.Equal(data[:4], []byte("RIFF")) || !bytes.Equal(data[8:12], []byte("WAVE")) {
		return record, fmt.Errorf("需提供双声道 RIFF/WAVE")
	}
	end := uint64(binary.LittleEndian.Uint32(data[4:])) + 8
	if end != uint64(len(data)) {
		return record, fmt.Errorf("RIFF 长度与数据不符")
	}
	var format, samples []byte
	for offset := 12; offset < len(data); {
		if len(data)-offset < 8 {
			return record, fmt.Errorf("块头不完整")
		}
		size := uint64(binary.LittleEndian.Uint32(data[offset+4:]))
		limit := uint64(offset) + 8 + size
		if limit+size%2 > end {
			return record, fmt.Errorf("WAV 数据块超出范围")
		}
		chunk := data[offset+8 : int(limit)]
		switch string(data[offset : offset+4]) {
		case "fmt ":
			if format != nil {
				return record, fmt.Errorf("重复格式块")
			}
			format = chunk
		case "data":
			if samples != nil {
				return record, fmt.Errorf("重复数据块")
			}
			samples = chunk
		}
		offset = int(limit + size%2)
	}
	if len(format) < 16 || binary.LittleEndian.Uint16(format) != 1 || binary.LittleEndian.Uint16(format[2:]) != 2 || binary.LittleEndian.Uint16(format[14:]) != 16 {
		return record, fmt.Errorf("仅支持双声道 PCM16")
	}
	rate := int(binary.LittleEndian.Uint32(format[4:]))
	if rate < 8000 || rate > 96000 || int(binary.LittleEndian.Uint32(format[8:])) != rate*4 || binary.LittleEndian.Uint16(format[12:]) != 4 {
		return record, fmt.Errorf("采样率或帧长度无效")
	}
	frames := len(samples) / 4
	if len(samples)%4 != 0 || frames < 1 || frames > min(rate*4, 131072) {
		return record, fmt.Errorf("PCM 帧数无效或超过限制")
	}
	record = Recording{Rate: rate, Mic: make([]float64, frames), Ref: make([]float64, frames), ClipMic: make([]bool, frames), ClipRef: make([]bool, frames)}
	for i := 0; i < frames; i++ {
		left := int16(binary.LittleEndian.Uint16(samples[4*i:]))
		right := int16(binary.LittleEndian.Uint16(samples[4*i+2:]))
		if left == -32768 || left == 32767 {
			record.ClipMic[i] = true
		}
		if right == -32768 || right == 32767 {
			record.ClipRef[i] = true
		}
		if record.clipped(i) {
			record.Clips++
		}
		record.Mic[i] = float64(left) / 32768
		record.Ref[i] = float64(right) / 32768
	}
	return record, nil
}
