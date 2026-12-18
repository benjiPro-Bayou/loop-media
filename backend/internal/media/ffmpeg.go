package media

import (
	"io"

	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/benjipro-bayou/loop-media/backend/internal/media/face"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
	"strings"
)

// ErrUnreadable means the file is not a video this pipeline accepts: an
// unknown container, no video stream, or one FFmpeg cannot decode.
var ErrUnreadable = errors.New("media: unreadable video")

// Only these demuxers may open an upload. Anything else (HLS or concat
// playlists, images, raw streams) is refused, so an upload cannot make
// FFmpeg read other files or URLs.
const allowedFormats = "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm"

// Probe describes a source video.
type Probe struct {
	Format     string // "mov" or "matroska"
	DurationMS int32
	Width      int32 // as displayed (rotation applied)
	Height     int32
	HasAudio   bool
	FPS        float64 // average frame rate of the video stream; 0 if unknown
	// CoverMS is the creator's cover frame (ADR 0045), set by the worker
	// from video.uploaded, not by probing; 0 means the default.
	CoverMS int32
}

// Rendition is one HLS variant.
type Rendition struct {
	Name      string // folder, e.g. "720p"
	Short     int32  // pixels on the short side
	VideoKbps int
}

// Ladder is the HLS rendition ladder, largest first. A source smaller
// than a rung skips it; the smallest rung is always produced.
var Ladder = []Rendition{
	{Name: "1080p", Short: 1080, VideoKbps: 5000},
	{Name: "720p", Short: 720, VideoKbps: 2800},
	{Name: "360p", Short: 360, VideoKbps: 800},
}

const audioKbps = 128

// FFmpeg runs ffprobe and ffmpeg binaries.
type FFmpeg struct {
	FFmpegPath  string // default "ffmpeg"
	FFprobePath string // default "ffprobe"
}

func (f FFmpeg) bin(p, def string) string {
	if p == "" {
		return def
	}
	return p
}

// Probe reads a file's container and first video stream.
func (f FFmpeg) Probe(ctx context.Context, path string) (Probe, error) {
	// #nosec G204 -- operator-configured binary, fixed flags; path is a file the worker wrote in its own work dir
	cmd := exec.CommandContext(ctx, f.bin(f.FFprobePath, "ffprobe"), "-v", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats,
		"-show_entries", "format=format_name,duration:stream=codec_type,width,height,avg_frame_rate:stream_side_data=rotation",
		"-of", "json", path)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Probe{}, ctx.Err()
		}
		return Probe{}, fmt.Errorf("%w: %s", ErrUnreadable, firstLine(stderr.String()))
	}
	return parseProbe(out.Bytes())
}

type probeJSON struct {
	Format struct {
		Name     string `json:"format_name"`
		Duration string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		Type     string `json:"codec_type"`
		Width    int32  `json:"width"`
		Height   int32  `json:"height"`
		AvgFPS   string `json:"avg_frame_rate"`
		SideData []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
}

func parseProbe(b []byte) (Probe, error) {
	var j probeJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return Probe{}, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	var p Probe
	switch {
	case strings.Contains(","+j.Format.Name+",", ",mov,") || strings.Contains(","+j.Format.Name+",", ",mp4,"):
		p.Format = "mov"
	case strings.Contains(","+j.Format.Name+",", ",matroska,") || strings.Contains(","+j.Format.Name+",", ",webm,"):
		p.Format = "matroska"
	default:
		return Probe{}, fmt.Errorf("%w: container %q", ErrUnreadable, j.Format.Name)
	}
	if d, err := strconv.ParseFloat(j.Format.Duration, 64); err == nil && d > 0 {
		// A duration too large for int32 milliseconds is saturated, so
		// the worker's length limit still rejects it.
		p.DurationMS = math.MaxInt32
		if d < math.MaxInt32/1000 {
			p.DurationMS = int32(math.Round(d * 1000))
		}
	}
	found := false
	for _, s := range j.Streams {
		switch s.Type {
		case "video":
			if found || s.Width <= 0 || s.Height <= 0 {
				continue
			}
			found = true
			p.Width, p.Height = s.Width, s.Height
			p.FPS = parseRate(s.AvgFPS)
			for _, sd := range s.SideData {
				if r := int(math.Abs(sd.Rotation)) % 180; r == 90 {
					p.Width, p.Height = p.Height, p.Width
				}
			}
		case "audio":
			p.HasAudio = true
		}
	}
	if !found {
		return Probe{}, fmt.Errorf("%w: no video stream", ErrUnreadable)
	}
	return p, nil
}

// parseRate reads an FFmpeg rate such as "30000/1001"; 0 if unusable.
func parseRate(r string) float64 {
	n, d, ok := strings.Cut(r, "/")
	num, err := strconv.ParseFloat(n, 64)
	if err != nil {
		return 0
	}
	den := 1.0
	if ok {
		if den, err = strconv.ParseFloat(d, 64); err != nil || den == 0 {
			return 0
		}
	}
	if f := num / den; f > 0 && f <= 240 {
		return f
	}
	return 0
}

// Output is what Transcode wrote into its folder.
type Output struct {
	Renditions []Rendition
	Width      int32 // of the largest rendition
	Height     int32
	// Audio is true when audio.m4a (the video's sound, ADR 0041) was
	// written.
	Audio bool
}

// Transcode writes an HLS ladder (<name>/index.m3u8 and segments),
// master.m3u8 and thumb.jpg into dir.
func (f FFmpeg) Transcode(ctx context.Context, src string, p Probe, dir string) (Output, error) {
	short := min(p.Width, p.Height)
	var out Output
	for i, r := range Ladder {
		last := i == len(Ladder)-1
		if r.Short > short && !(last && len(out.Renditions) == 0) {
			continue
		}
		target := min(r.Short, short) &^ 1 // even, never upscaled
		w, h := scaled(p.Width, p.Height, target)
		if err := os.MkdirAll(filepath.Join(dir, r.Name), 0o750); err != nil {
			return Output{}, err
		}
		args := []string{"-nostdin", "-hide_banner", "-loglevel", "error",
			"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
			"-map", "0:v:0", "-map", "0:a:0?",
			"-vf", fmt.Sprintf("scale=%d:%d", w, h),
			"-c:v", "libx264", "-preset", "veryfast", "-profile:v", "main", "-pix_fmt", "yuv420p",
			"-b:v", fmt.Sprintf("%dk", r.VideoKbps), "-maxrate", fmt.Sprintf("%dk", r.VideoKbps*3/2), "-bufsize", fmt.Sprintf("%dk", r.VideoKbps*2),
			"-force_key_frames", "expr:gte(t,n_forced*2)", "-sc_threshold", "0",
			"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps), "-ac", "2",
			"-f", "hls", "-hls_time", "4", "-hls_playlist_type", "vod", "-hls_flags", "independent_segments",
			"-hls_segment_filename", filepath.Join(dir, r.Name, "seg_%04d.ts"),
			filepath.Join(dir, r.Name, "index.m3u8")}
		if err := f.run(ctx, args); err != nil {
			return Output{}, err
		}
		if len(out.Renditions) == 0 {
			out.Width, out.Height = w, h
		}
		out.Renditions = append(out.Renditions, Rendition{Name: r.Name, Short: target, VideoKbps: r.VideoKbps})
	}
	// Thumbnail at the cover frame, else 1 s (or the middle of a shorter
	// clip), 360 px short side.
	at := 1.0
	if p.DurationMS > 0 && p.DurationMS < 2000 {
		at = float64(p.DurationMS) / 2000
	}
	if p.CoverMS > 0 && (p.DurationMS == 0 || p.CoverMS < p.DurationMS-100) {
		at = float64(p.CoverMS) / 1000
	}
	tw, th := scaled(p.Width, p.Height, min(360, short)&^1)
	if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-ss", strconv.FormatFloat(at, 'f', 3, 64),
		"-f", p.Format, "-i", src, "-frames:v", "1", "-vf", fmt.Sprintf("scale=%d:%d", tw, th), "-q:v", "4",
		filepath.Join(dir, "thumb.jpg")}); err != nil {
		return Output{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, "master.m3u8"), []byte(masterPlaylist(p, out)), 0o600); err != nil {
		return Output{}, err
	}
	// The sound other creators can use: the audio track alone, AAC in MP4.
	if p.HasAudio {
		if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
			"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
			"-map", "0:a:0", "-vn", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps), "-ac", "2",
			"-movflags", "+faststart", "-f", "mp4", filepath.Join(dir, "audio.m4a")}); err != nil {
			return Output{}, err
		}
		out.Audio = true
	}
	return out, nil
}

// Dub replaces the audio of src with sound (an audio.m4a this worker
// wrote earlier), looped and cut to the video's length (ADR 0041). The
// video stream is copied. It writes dir/dubbed.mkv.
func (f FFmpeg) Dub(ctx context.Context, src string, p Probe, sound, dir string) (string, Probe, error) {
	out := filepath.Join(dir, "dubbed.mkv")
	if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats,
		"-f", p.Format, "-i", src, "-stream_loop", "-1", "-f", "mov", "-i", sound,
		"-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps), "-ac", "2",
		"-t", strconv.FormatFloat(float64(p.DurationMS)/1000, 'f', 3, 64), "-f", "matroska", out}); err != nil {
		return "", Probe{}, err
	}
	dp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, dp, nil
}

// Bake writes src with the look applied (display orientation, high
// quality H.264, audio copied) to dir/baked.mkv and returns its path and
// probe. A neutral look returns src unchanged.
func (f FFmpeg) Bake(ctx context.Context, src string, p Probe, look Look, dir string) (string, Probe, error) {
	look = look.Clean()
	cube := filepath.Join(dir, "look.cube")
	if strings.ContainsAny(cube, "'\\:,;[]") {
		return "", Probe{}, fmt.Errorf("media: work dir %q cannot be used in a filter graph", dir)
	}
	graph, useCube := look.filterGraph(p.Width, p.Height, cube)
	d := look.decor()
	if graph == "" && look.Slim == 0 && !d.any() {
		return src, p, nil
	}
	if graph == "" && look.Slim == 0 {
		return f.decorate(ctx, src, p, d, dir)
	}
	if useCube {
		if err := look.Colour().writeCube(cube); err != nil {
			return "", Probe{}, err
		}
	}
	out := filepath.Join(dir, "baked.mkv")
	encode := []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-pix_fmt", "yuv420p",
		"-c:a", "copy", "-f", "matroska", out}
	if graph != "" {
		encode = append([]string{"-vf", graph}, encode...)
	}
	var err error
	if look.Slim > 0 {
		err = f.bakeSlim(ctx, src, p, look.Slim, encode)
	} else {
		err = f.run(ctx, append([]string{"-nostdin", "-hide_banner", "-loglevel", "error",
			"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
			"-map", "0:v:0", "-map", "0:a:0?"}, encode...))
	}
	if err != nil {
		return "", Probe{}, err
	}
	bp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	if d.any() {
		return f.decorate(ctx, out, bp, d, dir)
	}
	return out, bp, nil
}

// decorate draws animated effects and AR masks (ADR 0050) on every frame
// in Go, finding faces every third frame when a mask needs them, writing
// dir/decorated.mkv.
func (f FFmpeg) decorate(ctx context.Context, src string, p Probe, d decor, dir string) (string, Probe, error) {
	out := filepath.Join(dir, "decorated.mkv")
	encode := []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-pix_fmt", "yuv420p",
		"-c:a", "copy", "-f", "matroska", out}
	fps := p.FPS
	if fps <= 0 {
		fps = 30
	}
	var tracker face.Tracker
	var faces []face.Face
	err := f.frameLoop(ctx, src, p, encode, func(n int, in, outFrame []byte) {
		if d.mask > 0 && n%3 == 0 {
			faces = tracker.Update(face.Detect(in, int(p.Width), int(p.Height)))
		}
		copy(outFrame, in)
		d.frame(outFrame, int(p.Width), int(p.Height), float64(n)/fps, faces)
	})
	if err != nil {
		return "", Probe{}, err
	}
	dp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, dp, nil
}

// bakeSlim decodes the video to raw RGB frames at a constant rate, finds
// and tracks faces (every third frame) and slims them in Go, then encodes
// the frames with the rest of the look and the original audio.
func (f FFmpeg) bakeSlim(ctx context.Context, src string, p Probe, slim float64, encode []string) error {
	var tracker face.Tracker
	var faces []face.Face
	return f.frameLoop(ctx, src, p, encode, func(n int, in, out []byte) {
		if n%3 == 0 {
			faces = tracker.Update(face.Detect(in, int(p.Width), int(p.Height)))
		}
		copy(out, in)
		face.Warp(out, in, int(p.Width), int(p.Height), faces, slim)
	})
}

// frameLoop decodes src to raw RGB frames at a constant rate, lets fn
// turn each frame (in) into the output frame (out), and encodes the
// result with encode and src's audio.
func (f FFmpeg) frameLoop(ctx context.Context, src string, p Probe, encode []string, fn func(n int, in, out []byte)) error {
	w, h := int(p.Width), int(p.Height)
	if w < 2 || h < 2 || w*h > 4096*4096 {
		return fmt.Errorf("%w: frame size %dx%d", ErrUnreadable, w, h)
	}
	fps := p.FPS
	if fps <= 0 {
		fps = 30
	}
	rate := strconv.FormatFloat(fps, 'f', 6, 64)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// #nosec G204 -- operator-configured binary; fixed flags and a work-dir path
	dec := exec.CommandContext(ctx, f.bin(f.FFmpegPath, "ffmpeg"), "-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
		"-map", "0:v:0", "-fps_mode", "cfr", "-r", rate, "-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	var decErr, encErr bytes.Buffer
	dec.Stderr = &decErr
	frames, err := dec.StdoutPipe()
	if err != nil {
		return err
	}
	// #nosec G204 -- operator-configured binary; fixed flags, numbers formatted here and work-dir paths
	enc := exec.CommandContext(ctx, f.bin(f.FFmpegPath, "ffmpeg"), append([]string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "rawvideo", "-pix_fmt", "rgb24", "-video_size", fmt.Sprintf("%dx%d", w, h), "-framerate", rate, "-i", "pipe:0",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
		"-map", "0:v:0", "-map", "1:a:0?"}, encode...)...)
	enc.Stderr = &encErr
	sink, err := enc.StdinPipe()
	if err != nil {
		return err
	}
	if err := dec.Start(); err != nil {
		return err
	}
	if err := enc.Start(); err != nil {
		cancel()
		_ = dec.Wait()
		return err
	}
	in := make([]byte, w*h*3)
	out := make([]byte, w*h*3)
	var loopErr error
	for n := 0; ; n++ {
		if _, err := io.ReadFull(frames, in); err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				loopErr = err
			}
			break
		}
		fn(n, in, out)
		if _, err := sink.Write(out); err != nil {
			loopErr = err
			break
		}
	}
	_ = sink.Close()
	if loopErr != nil {
		cancel()
	}
	decWait, encWait := dec.Wait(), enc.Wait()
	switch {
	case ctx.Err() != nil && loopErr == nil:
		return ctx.Err()
	case encWait != nil:
		return fmt.Errorf("%w: %s", ErrUnreadable, firstLine(encErr.String()))
	case decWait != nil:
		return fmt.Errorf("%w: %s", ErrUnreadable, firstLine(decErr.String()))
	}
	return loopErr
}

// scaled keeps the aspect ratio with the short side at target; both sides
// even, as H.264 4:2:0 needs.
func scaled(w, h, target int32) (int32, int32) {
	if target < 2 {
		target = 2
	}
	if w <= h {
		nh := int32(math.Round(float64(h)*float64(target)/float64(w))) &^ 1
		return target, max(nh, 2)
	}
	nw := int32(math.Round(float64(w)*float64(target)/float64(h))) &^ 1
	return max(nw, 2), target
}

func masterPlaylist(p Probe, o Output) string {
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for _, r := range o.Renditions {
		w, h := scaled(p.Width, p.Height, r.Short)
		bw := (r.VideoKbps*3/2 + audioKbps) * 1000
		codecs := `avc1.4d401f`
		if p.HasAudio {
			codecs += `,mp4a.40.2`
		}
		fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,RESOLUTION=%dx%d,CODECS=\"%s\"\n%s/index.m3u8\n", bw, w, h, codecs, r.Name)
	}
	return b.String()
}

func (f FFmpeg) run(ctx context.Context, args []string) error {
	// #nosec G204 -- operator-configured binary; args are built by Transcode from fixed flags and work-dir paths
	cmd := exec.CommandContext(ctx, f.bin(f.FFmpegPath, "ffmpeg"), args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s", ErrUnreadable, firstLine(stderr.String()))
	}
	return nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// SampleFrames decodes one frame every interval (at most max frames),
// scaled so the long side is at most 512 pixels, and passes each as packed
// RGB to fn with its time. Used for hash-list matching (ADR 0054).
func (f FFmpeg) SampleFrames(ctx context.Context, src string, p Probe, interval time.Duration, maxFrames int, fn func(ms int32, rgb []byte, w, h int)) error {
	if p.Width < 2 || p.Height < 2 || interval <= 0 || maxFrames <= 0 {
		return fmt.Errorf("%w: frame size %dx%d", ErrUnreadable, p.Width, p.Height)
	}
	w, h := int(p.Width), int(p.Height)
	if long := max(w, h); long > 512 {
		w, h = max(2, w*512/long), max(2, h*512/long)
	}
	fps := strconv.FormatFloat(float64(time.Second)/float64(interval), 'f', 6, 64)
	// #nosec G204 -- operator-configured binary; fixed flags, numbers formatted here and a work-dir path
	cmd := exec.CommandContext(ctx, f.bin(f.FFmpegPath, "ffmpeg"), "-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
		"-map", "0:v:0", "-vf", fmt.Sprintf("fps=%s,scale=%d:%d", fps, w, h), "-frames:v", strconv.Itoa(maxFrames),
		"-f", "rawvideo", "-pix_fmt", "rgb24", "pipe:1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	frame := make([]byte, w*h*3)
	for n := 0; ; n++ {
		if _, err := io.ReadFull(out, frame); err != nil {
			break
		}
		fn(int32(time.Duration(n)*interval/time.Millisecond), frame, w, h) // #nosec G115 -- at most maxFrames intervals
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %s", ErrUnreadable, firstLine(stderr.String()))
	}
	return nil
}
