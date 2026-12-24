package sfu

import (
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
)

func TestLiveStoryReplayFromRTP(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg is required to test replay encoding")
	}
	for _, tc := range []struct {
		name, encoder string
		payloadType   uint8
		payloader     rtp.Payloader
	}{
		{"VP8", "libvpx", 100, &codecs.VP8Payloader{}},
		{"VP9", "libvpx-vp9", 102, &codecs.VP9Payloader{FlexibleMode: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recording, err := newLiveStoryRecording(ffmpeg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(recording.discard)
			framesPath := filepath.Join(t.TempDir(), "test.ivf")
			if output, err := exec.CommandContext(t.Context(), ffmpeg, "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=160x96:rate=10",
				"-t", "1", "-threads", "1", "-c:v", tc.encoder, "-f", "ivf", framesPath).CombinedOutput(); err != nil {
				t.Fatalf("generate video frames: %v: %s", err, output)
			}
			frames, err := os.Open(framesPath)
			if err != nil {
				t.Fatal(err)
			}
			defer frames.Close()
			if _, err := frames.Seek(32, io.SeekStart); err != nil {
				t.Fatal(err)
			}
			write := func(pkt rtp.Packet, audio bool) {
				t.Helper()
				raw, err := pkt.Marshal()
				if err != nil {
					t.Fatal(err)
				}
				recording.write(raw, audio)
			}
			var sequence uint16
			for timestamp := uint32(90000); ; timestamp += 9000 {
				var header [12]byte
				if _, err := io.ReadFull(frames, header[:]); err == io.EOF {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				frame := make([]byte, binary.LittleEndian.Uint32(header[:4]))
				if _, err := io.ReadFull(frames, frame); err != nil {
					t.Fatal(err)
				}
				payloads := tc.payloader.Payload(800, frame)
				for i, payload := range payloads {
					sequence++
					write(rtp.Packet{Header: rtp.Header{Version: 2, Marker: i == len(payloads)-1,
						PayloadType: tc.payloadType, SequenceNumber: sequence, Timestamp: timestamp, SSRC: 1234}, Payload: payload}, false)
				}
			}
			for i := uint16(0); i < 50; i++ {
				write(rtp.Packet{Header: rtp.Header{Version: 2, PayloadType: 111, SequenceNumber: i,
					Timestamp: 48000 + uint32(i)*960, SSRC: 4321}, Payload: []byte{0xf8, 0xff, 0xfe}}, true)
			}
			replay, err := recording.render(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(replay.MP4) < 8 || string(replay.MP4[4:8]) != "ftyp" || !replay.HasAudio ||
				replay.Width <= 0 || replay.Height <= 0 || replay.Duration < 0.8 || replay.Duration > 1.5 {
				t.Fatalf("invalid replay: %d bytes, %dx%d, %.2fs, audio %v",
					len(replay.MP4), replay.Width, replay.Height, replay.Duration, replay.HasAudio)
			}
		})
	}
}
