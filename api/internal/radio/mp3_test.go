package radio

import (
	"testing"
	"time"
)

func makeMP3Frame(bitrateKbps int, withXing bool) []byte {
	var bitrateIdx byte
	switch bitrateKbps {
	case 128:
		bitrateIdx = 9
	case 192:
		bitrateIdx = 11
	case 320:
		bitrateIdx = 14
	default:
		panic("unsupported test bitrate")
	}

	b1 := byte(0xFF)
	b2 := byte(0xFB)
	b3 := (bitrateIdx << 4) | (0 << 2)
	b4 := byte(0x00) // Stereo

	frameLen := 144 * (bitrateKbps * 1000) / 44100
	frame := make([]byte, frameLen)
	frame[0], frame[1], frame[2], frame[3] = b1, b2, b3, b4

	if withXing && frameLen > 40 {
		copy(frame[36:40], "Xing")
	}
	return frame
}

func makeID3v2Header(payloadSize int) []byte {
	header := make([]byte, 10+payloadSize)
	copy(header[0:3], "ID3")
	header[3] = 3 // v2.3
	header[6] = byte((payloadSize >> 21) & 0x7F)
	header[7] = byte((payloadSize >> 14) & 0x7F)
	header[8] = byte((payloadSize >> 7) & 0x7F)
	header[9] = byte(payloadSize & 0x7F)
	return header
}

func TestParseMP3Frames_VBRAndHeaders(t *testing.T) {
	var stream []byte

	id3 := makeID3v2Header(128)
	stream = append(stream, id3...)

	xing := makeMP3Frame(128, true)
	stream = append(stream, xing...)

	f1 := makeMP3Frame(128, false)
	f2 := makeMP3Frame(192, false)
	f3 := makeMP3Frame(320, false)

	expectedF1Offset := len(stream)
	stream = append(stream, f1...)
	expectedF2Offset := len(stream)
	stream = append(stream, f2...)
	expectedF3Offset := len(stream)
	stream = append(stream, f3...)

	frames, totalDur := ParseMP3Frames(stream)

	if len(frames) != 3 {
		t.Fatalf("expected 3 audio frames, got %d", len(frames))
	}

	if frames[0].Offset != expectedF1Offset || frames[0].Length != len(f1) {
		t.Errorf("frame 0 mismatch: got offset=%d len=%d, want offset=%d len=%d",
			frames[0].Offset, frames[0].Length, expectedF1Offset, len(f1))
	}
	if frames[1].Offset != expectedF2Offset || frames[1].Length != len(f2) {
		t.Errorf("frame 1 mismatch: got offset=%d len=%d, want offset=%d len=%d",
			frames[1].Offset, frames[1].Length, expectedF2Offset, len(f2))
	}
	if frames[2].Offset != expectedF3Offset || frames[2].Length != len(f3) {
		t.Errorf("frame 2 mismatch: got offset=%d len=%d, want offset=%d len=%d",
			frames[2].Offset, frames[2].Length, expectedF3Offset, len(f3))
	}

	singleFrameDur := (1152 * time.Second) / 44100
	wantTotal := singleFrameDur * 3
	if totalDur != wantTotal {
		t.Errorf("total duration mismatch: got %v, want %v", totalDur, wantTotal)
	}
}

func TestParseMP3Frames_InvalidData(t *testing.T) {
	frames, dur := ParseMP3Frames([]byte("not an mp3 file at all"))
	if len(frames) != 0 || dur != 0 {
		t.Errorf("expected empty result for non-mp3 data, got %d frames, dur %v", len(frames), dur)
	}
}

func TestFindFrameIndex(t *testing.T) {
	frames := []Frame{
		{Offset: 0, Length: 100, Timestamp: 0},
		{Offset: 100, Length: 100, Timestamp: 26 * time.Millisecond},
		{Offset: 200, Length: 100, Timestamp: 52 * time.Millisecond},
		{Offset: 300, Length: 100, Timestamp: 78 * time.Millisecond},
	}

	tests := []struct {
		target time.Duration
		want   int
	}{
		{-10 * time.Millisecond, 0},
		{0, 0},
		{15 * time.Millisecond, 1},
		{26 * time.Millisecond, 1},
		{40 * time.Millisecond, 2},
		{5 * time.Second, 3},
	}

	for _, tc := range tests {
		got := FindFrameIndex(frames, tc.target)
		if got != tc.want {
			t.Errorf("FindFrameIndex(%v) = %d, want %d", tc.target, got, tc.want)
		}
	}
}
