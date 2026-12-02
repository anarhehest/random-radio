package radio

import (
	"sort"
	"time"
)

type Frame struct {
	Offset    int
	Length    int
	Timestamp time.Duration
}

var (
	mpeg1L3Bitrates = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	mpeg2L3Bitrates = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	mpeg1Rates      = [4]int{44100, 48000, 32000, 0}
	mpeg2Rates      = [4]int{22050, 24000, 16000, 0}
	mpeg25Rates     = [4]int{11025, 12000, 8000, 0}
)

func ParseMP3Frames(data []byte) ([]Frame, time.Duration) {
	pos := 0
	if len(data) >= 10 && string(data[:3]) == "ID3" {
		tagSize := (int(data[6]&0x7f) << 21) |
			(int(data[7]&0x7f) << 14) |
			(int(data[8]&0x7f) << 7) |
			int(data[9]&0x7f)
		pos = 10 + tagSize
	}

	var frames []Frame
	var currentTime time.Duration

	for pos+4 <= len(data) {
		if data[pos] != 0xFF || (data[pos+1]&0xE0) != 0xE0 {
			pos++
			continue
		}

		versionBits := (data[pos+1] >> 3) & 0x03
		layerBits := (data[pos+1] >> 1) & 0x03
		bitrateIdx := (data[pos+2] >> 4) & 0x0F
		rateIdx := (data[pos+2] >> 2) & 0x03
		padding := int((data[pos+2] >> 1) & 0x01)

		if versionBits == 1 || layerBits != 1 || bitrateIdx == 0 || bitrateIdx == 15 || rateIdx == 3 {
			pos++
			continue
		}

		var bitrate, sampleRate, samplesPerFrame int
		if versionBits == 3 { // MPEG-1
			bitrate = mpeg1L3Bitrates[bitrateIdx] * 1000
			sampleRate = mpeg1Rates[rateIdx]
			samplesPerFrame = 1152
		} else { // MPEG-2 или MPEG-2.5
			bitrate = mpeg2L3Bitrates[bitrateIdx] * 1000
			if versionBits == 2 {
				sampleRate = mpeg2Rates[rateIdx]
			} else {
				sampleRate = mpeg25Rates[rateIdx]
			}
			samplesPerFrame = 576
		}

		if bitrate == 0 || sampleRate == 0 {
			pos++
			continue
		}

		frameLen := (samplesPerFrame/8)*bitrate/sampleRate + padding
		if frameLen <= 0 || pos+frameLen > len(data) {
			break
		}

		if len(frames) == 0 && isXingHeader(data[pos:pos+frameLen]) {
			pos += frameLen
			continue
		}

		frames = append(frames, Frame{
			Offset:    pos,
			Length:    frameLen,
			Timestamp: currentTime,
		})

		frameDur := time.Duration(float64(samplesPerFrame) / float64(sampleRate) * float64(time.Second))
		currentTime += frameDur
		pos += frameLen
	}

	return frames, currentTime
}

func isXingHeader(frame []byte) bool {
	if len(frame) < 40 {
		return false
	}
	for i := 4; i <= 36 && i+4 <= len(frame); i++ {
		tag := string(frame[i : i+4])
		if tag == "Xing" || tag == "Info" {
			return true
		}
	}
	return false
}

func FindFrameIndex(frames []Frame, target time.Duration) int {
	if len(frames) == 0 || target <= 0 {
		return 0
	}
	idx := sort.Search(len(frames), func(i int) bool {
		return frames[i].Timestamp >= target
	})
	if idx >= len(frames) {
		return len(frames) - 1
	}
	return idx
}
