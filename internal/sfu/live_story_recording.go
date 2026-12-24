package sfu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4/pkg/media/ivfwriter"
	"github.com/pion/webrtc/v4/pkg/media/oggwriter"
)

// LiveStoryReplay is a finished MP4, ready for the ordinary story document store.
type LiveStoryReplay struct {
	MP4           []byte
	Width, Height int
	Duration      float64
	HasAudio      bool
}

const (
	maxLiveStoryInputBytes  = 64 << 20
	maxLiveStoryReplayBytes = 64 << 20
)

// Writers consume Opus, VP8 and VP9 after SRTP decryption, from the host's
// main endpoint only. The SFU already selects the lowest simulcast layer.
type liveStoryRecording struct {
	mu            sync.Mutex
	dir           string
	ffmpeg, probe string
	video         *ivfwriter.IVFWriter
	audio         *oggwriter.OggWriter
	videoSSRC     uint32
	audioSSRC     uint32
	videoStart    time.Time
	audioStart    time.Time
	closed        bool
	inputBytes    int
}

func newLiveStoryRecording(ffmpeg string) (*liveStoryRecording, error) {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	path, err := exec.LookPath(ffmpeg)
	if err != nil {
		return nil, err
	}
	probe, err := exec.LookPath(filepath.Join(filepath.Dir(path), "ffprobe"))
	if err != nil {
		probe, err = exec.LookPath("ffprobe")
		if err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "owpg-live-story-")
	if err != nil {
		return nil, err
	}
	return &liveStoryRecording{dir: dir, ffmpeg: path, probe: probe}, nil
}

func (r *liveStoryRecording) write(data []byte, audio bool) {
	var pkt rtp.Packet
	if pkt.Unmarshal(data) != nil || len(pkt.Payload) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.inputBytes >= maxLiveStoryInputBytes {
		return
	}
	switch {
	case audio && pkt.PayloadType == 111:
		if r.audio == nil {
			w, err := oggwriter.New(filepath.Join(r.dir, "audio.ogg"), 48000, 2)
			if err != nil {
				return
			}
			r.audio, r.audioSSRC, r.audioStart = w, pkt.SSRC, time.Now()
		}
		if pkt.SSRC == r.audioSSRC {
			_ = r.audio.WriteRTP(&pkt)
			r.inputBytes += len(data)
		}
	case !audio && (pkt.PayloadType == 100 || pkt.PayloadType == 102):
		if r.video == nil {
			codec := "video/VP8"
			if pkt.PayloadType == 102 {
				codec = "video/VP9"
			}
			w, err := ivfwriter.New(filepath.Join(r.dir, "video.ivf"), ivfwriter.WithCodec(codec))
			if err != nil {
				return
			}
			r.video, r.videoSSRC, r.videoStart = w, pkt.SSRC, time.Now()
		}
		if pkt.SSRC == r.videoSSRC {
			_ = r.video.WriteRTP(&pkt)
			r.inputBytes += len(data)
		}
	}
}

func (r *liveStoryRecording) closeWriters() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	r.closed = true
	if r.video != nil {
		_ = r.video.Close()
	}
	if r.audio != nil {
		_ = r.audio.Close()
	}
}

func (r *liveStoryRecording) discard() {
	r.closeWriters()
	_ = os.RemoveAll(r.dir)
}

func (s *pionSFU) FinishLiveStoryRecording(ctx context.Context, callID int64) (LiveStoryReplay, error) {
	s.mu.Lock()
	recording := s.recordings[callID]
	delete(s.recordings, callID)
	s.mu.Unlock()
	_ = s.CloseRoom(ctx, callID)
	if recording == nil {
		return LiveStoryReplay{}, nil
	}
	return recording.render(ctx)
}

func (r *liveStoryRecording) render(ctx context.Context) (LiveStoryReplay, error) {
	r.closeWriters()
	defer os.RemoveAll(r.dir)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	videoPath := filepath.Join(r.dir, "video.ivf")
	audioPath := filepath.Join(r.dir, "audio.ogg")
	video, _ := os.Stat(videoPath)
	audio, _ := os.Stat(audioPath)
	hasVideo := video != nil && video.Size() > 32
	hasAudio := audio != nil && audio.Size() > 100
	if !hasVideo && !hasAudio {
		return LiveStoryReplay{}, nil
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	if hasVideo {
		args = append(args, "-i", videoPath)
	} else {
		args = append(args, "-f", "lavfi", "-i", "color=c=black:s=360x640:r=10")
	}
	if hasAudio {
		if hasVideo {
			offset := r.audioStart.Sub(r.videoStart).Seconds()
			if offset > 0 {
				args = append(args, "-itsoffset", strconv.FormatFloat(offset, 'f', 3, 64))
			} else if offset < 0 {
				args = append(args, "-ss", strconv.FormatFloat(-offset, 'f', 3, 64))
			}
		}
		args = append(args, "-i", audioPath, "-c:a", "aac", "-b:a", "64k")
	}
	if !hasVideo {
		args = append(args, "-shortest")
	}
	output := filepath.Join(r.dir, "story.mp4")
	args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-threads", "2",
		"-vf", "scale=720:1280:force_original_aspect_ratio=decrease:force_divisible_by=2",
		"-b:v", "650k", "-maxrate", "850k", "-bufsize", "1700k", "-movflags", "+faststart",
		"-fs", strconv.Itoa(maxLiveStoryReplayBytes), output)
	if out, err := exec.CommandContext(ctx, r.ffmpeg, args...).CombinedOutput(); err != nil {
		return LiveStoryReplay{}, fmt.Errorf("render live story replay: %w: %.300s", err, out)
	}
	info, err := os.Stat(output)
	if err != nil || info.Size() <= 0 || info.Size() > maxLiveStoryReplayBytes+(1<<20) {
		return LiveStoryReplay{}, errors.New("live story MP4 outside size limits")
	}
	infoJSON, err := exec.CommandContext(ctx, r.probe, "-v", "error", "-show_entries",
		"stream=width,height,codec_type:format=duration", "-of", "json", output).Output()
	if err != nil {
		return LiveStoryReplay{}, err
	}
	var metadata struct {
		Streams []struct {
			Width, Height int
			CodecType     string `json:"codec_type"`
		}
		Format struct{ Duration string }
	}
	if err := json.Unmarshal(infoJSON, &metadata); err != nil {
		return LiveStoryReplay{}, err
	}
	var replay LiveStoryReplay
	for _, stream := range metadata.Streams {
		if stream.CodecType == "video" {
			replay.Width, replay.Height = stream.Width, stream.Height
		}
		if stream.CodecType == "audio" {
			replay.HasAudio = true
		}
	}
	replay.Duration, _ = strconv.ParseFloat(metadata.Format.Duration, 64)
	if replay.Width <= 0 || replay.Height <= 0 || replay.Duration <= 0 {
		return LiveStoryReplay{}, errors.New("live story MP4 is missing video metadata")
	}
	replay.MP4, err = os.ReadFile(output)
	return replay, err
}
