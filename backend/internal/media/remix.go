package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Remix is video.uploaded's "remix" (ADR 0047): join the upload with
// another published video's renditions.
type Remix struct {
	Kind         string `json:"kind"`             // duet or stitch
	Layout       string `json:"layout,omitempty"` // side, stack or react
	Swap         bool   `json:"swap,omitempty"`
	StitchMS     int32  `json:"stitch_ms,omitempty"`
	SourcePrefix string `json:"source_prefix"`
}

// Joiner joins an upload with another video (Duet and Stitch).
type Joiner interface {
	// Join writes dir/remixed.mkv: mine (the upload, already edited)
	// with source (a local HLS playlist).
	Join(ctx context.Context, mine string, p Probe, source string, r Remix, dir string) (string, Probe, error)
}

var (
	remixPrefix   = regexp.MustCompile(`^videos/[0-9a-f-]{36}/[0-9a-f]{32}$`)
	renditionName = regexp.MustCompile(`^[0-9a-z]{1,16}$`)
	segmentName   = regexp.MustCompile(`^seg_[0-9]{4,6}\.ts$`)
)

func (r Remix) clean() Remix {
	if r.Kind == "stitch" {
		if r.StitchMS == 0 {
			r.StitchMS = 5000
		}
		r.StitchMS = min(max(r.StitchMS, 1000), 5000)
		return r
	}
	r.Kind = "duet"
	if r.Layout != "stack" && r.Layout != "react" {
		r.Layout = "side"
	}
	return r
}

// need is how much of the source the join uses.
func (r Remix) need(p Probe) int32 {
	if r.Kind == "stitch" {
		return r.StitchMS
	}
	return p.DurationMS
}

// pickRendition chooses from a master playlist the smallest rendition
// at least 720 pixels on its short side, else the largest.
func pickRendition(master string) (string, error) {
	best, bestShort, top, topShort := "", 0, "", 0
	sc := bufio.NewScanner(strings.NewReader(master))
	short := -1
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(l, "#EXT-X-STREAM-INF:"):
			short = 0
			if i := strings.Index(l, "RESOLUTION="); i >= 0 {
				var w, h int
				if _, err := fmt.Sscanf(l[i+len("RESOLUTION="):], "%dx%d", &w, &h); err == nil {
					short = min(w, h)
				}
			}
		case short >= 0 && l != "" && !strings.HasPrefix(l, "#"):
			name, ok := strings.CutSuffix(l, "/index.m3u8")
			if ok && renditionName.MatchString(name) {
				if short >= 720 && (best == "" || short < bestShort) {
					best, bestShort = name, short
				}
				if top == "" || short > topShort {
					top, topShort = name, short
				}
			}
			short = -1
		}
	}
	if best != "" {
		return best, nil
	}
	if top != "" {
		return top, nil
	}
	return "", fmt.Errorf("no rendition in master playlist")
}

type segment struct {
	name string
	sec  float64
}

// segments reads a media playlist's segments and target duration.
func segments(index string) ([]segment, int, error) {
	var out []segment
	target, dur := 0, -1.0
	sc := bufio.NewScanner(strings.NewReader(index))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		switch {
		case strings.HasPrefix(l, "#EXT-X-TARGETDURATION:"):
			target, _ = strconv.Atoi(strings.TrimPrefix(l, "#EXT-X-TARGETDURATION:"))
		case strings.HasPrefix(l, "#EXTINF:"):
			v, _, _ := strings.Cut(strings.TrimPrefix(l, "#EXTINF:"), ",")
			d, err := strconv.ParseFloat(v, 64)
			if err != nil || d <= 0 {
				return nil, 0, fmt.Errorf("bad segment duration %q", v)
			}
			dur = d
		case dur > 0 && l != "" && !strings.HasPrefix(l, "#"):
			if !segmentName.MatchString(l) {
				return nil, 0, fmt.Errorf("segment name %q refused", l)
			}
			out = append(out, segment{l, dur})
			dur = -1
		}
	}
	if len(out) == 0 || target < 1 {
		return nil, 0, fmt.Errorf("empty media playlist")
	}
	return out, target, nil
}

// fetchSource downloads the start of a published video (enough segments
// of one rendition to cover needMS) and writes a local playlist for
// them, dir/source/index.m3u8.
func (w *Worker) fetchSource(ctx context.Context, prefix string, needMS int32, dir string) (string, error) {
	if !remixPrefix.MatchString(prefix) {
		return "", fmt.Errorf("source prefix %q refused", prefix)
	}
	sdir := filepath.Join(dir, "source")
	if err := os.MkdirAll(sdir, 0o700); err != nil {
		return "", err
	}
	read := func(key, name string) (string, error) {
		path := filepath.Join(sdir, name)
		if err := w.Store.FGet(ctx, w.Buckets.Media, key, path); err != nil {
			return "", fmt.Errorf("download %s: %w", key, err)
		}
		b, err := os.ReadFile(path) // #nosec G304 -- fixed name in the worker's own temp dir
		return string(b), err
	}
	master, err := read(prefix+"/master.m3u8", "master.m3u8")
	if err != nil {
		return "", err
	}
	rendition, err := pickRendition(master)
	if err != nil {
		return "", err
	}
	index, err := read(prefix+"/"+rendition+"/index.m3u8", "remote.m3u8")
	if err != nil {
		return "", err
	}
	segs, target, err := segments(index)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:%d\n#EXT-X-MEDIA-SEQUENCE:0\n#EXT-X-PLAYLIST-TYPE:VOD\n", target)
	got := 0.0
	for _, s := range segs {
		if got*1000 >= float64(needMS)+1000 {
			break
		}
		if err := w.Store.FGet(ctx, w.Buckets.Media, prefix+"/"+rendition+"/"+s.name, filepath.Join(sdir, s.name)); err != nil {
			return "", fmt.Errorf("download segment: %w", err)
		}
		fmt.Fprintf(&b, "#EXTINF:%.6f,\n%s\n", s.sec, s.name)
		got += s.sec
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	out := filepath.Join(sdir, "index.m3u8")
	return out, os.WriteFile(out, []byte(b.String()), 0o600)
}

// fill scales and crops to exactly w x h; fit letterboxes into it.
func fill(w, h int) string {
	return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,setsar=1,fps=%d,format=yuv420p", w, h, w, h, postFPS)
}

func fit(w, h int) string {
	return fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,setsar=1,fps=%d,format=yuv420p", w, h, w, h, postFPS)
}

const remixAudio = "aresample=48000,aformat=sample_fmts=fltp:channel_layouts=stereo"

// audioIn is input i's audio as a filter label source: its own track, or
// silence.
func audioIn(i int, has bool) string {
	if has {
		return fmt.Sprintf("[%d:a:0]%s", i, remixAudio)
	}
	return "anullsrc=r=48000:cl=stereo"
}

// remixGraph builds the filter graph. Input 0 is the upload (mine),
// input 1 the source; both end in [v] and [a].
func remixGraph(r Remix, mine, source Probe) string {
	sec := func(ms int32) string { return ffNum(float64(ms) / 1000) }
	if r.Kind == "stitch" {
		s := sec(min(r.StitchMS, max(source.DurationMS, 1)))
		m := sec(mine.DurationMS)
		return strings.Join([]string{
			"[1:v:0]trim=0:" + s + ",setpts=PTS-STARTPTS," + fit(postW, postH) + "[v1]",
			"[0:v:0]setpts=PTS-STARTPTS," + fit(postW, postH) + "[v0]",
			audioIn(1, source.HasAudio) + ",atrim=0:" + s + ",asetpts=PTS-STARTPTS,apad=whole_dur=" + s + "[a1]",
			audioIn(0, mine.HasAudio) + ",atrim=0:" + m + ",asetpts=PTS-STARTPTS,apad=whole_dur=" + m + "[a0]",
			"[v1][a1][v0][a0]concat=n=2:v=1:a=1[v][a]",
		}, ";")
	}
	d := sec(mine.DurationMS)
	// The source plays from its start; a shorter one holds its last frame.
	src := "[1:v:0]setpts=PTS-STARTPTS,tpad=stop_mode=clone:stop_duration=" + d + ","
	me := "[0:v:0]setpts=PTS-STARTPTS,"
	var parts []string
	switch r.Layout {
	case "react":
		big, small := src, me
		if r.Swap {
			big, small = me, src
		}
		parts = []string{
			big + fill(postW, postH) + "[big]",
			small + fill(396, 566) + ",pad=408:578:6:6:white[small]",
			"[big][small]overlay=W-w-36:H-h-200:shortest=0[v]",
		}
	case "stack":
		parts = []string{me + fill(postW, postH/2) + "[m]", src + fill(postW, postH/2) + "[s]"}
		if r.Swap {
			parts = append(parts, "[s][m]vstack=inputs=2[v]")
		} else {
			parts = append(parts, "[m][s]vstack=inputs=2[v]")
		}
	default: // side by side, letterboxed into the portrait frame
		parts = []string{me + fill(postW/2, postH/2) + "[m]", src + fill(postW/2, postH/2) + "[s]"}
		order := "[m][s]"
		if r.Swap {
			order = "[s][m]"
		}
		parts = append(parts, order+"hstack=inputs=2,pad="+strconv.Itoa(postW)+":"+strconv.Itoa(postH)+":0:(oh-ih)/2:black[v]")
	}
	parts = append(parts,
		audioIn(0, mine.HasAudio)+",apad[a0]",
		audioIn(1, source.HasAudio)+",apad[a1]",
		"[a0][a1]amix=inputs=2:duration=longest:normalize=0[a]")
	return strings.Join(parts, ";")
}

// Join implements Joiner with FFmpeg. The result is as long as the
// upload (Duet) or the stitched start plus the upload (Stitch).
func (f FFmpeg) Join(ctx context.Context, mine string, p Probe, source string, r Remix, dir string) (string, Probe, error) {
	r = r.clean()
	sp, err := f.probeHLS(ctx, source)
	if err != nil {
		return "", Probe{}, fmt.Errorf("probe source: %w", err)
	}
	total := p.DurationMS
	if r.Kind == "stitch" {
		total += min(r.StitchMS, sp.DurationMS)
	}
	out := filepath.Join(dir, "remixed.mkv")
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", mine,
		"-protocol_whitelist", "file", "-format_whitelist", "hls,mpegts", "-f", "hls", "-i", source,
		"-filter_complex", remixGraph(r, p, sp), "-map", "[v]", "-map", "[a]",
		"-t", ffNum(float64(total) / 1000),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps), "-f", "matroska", out}
	if err := f.run(ctx, args); err != nil {
		return "", Probe{}, err
	}
	rp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, rp, nil
}

// probeHLS reads the duration and streams of a local HLS playlist.
func (f FFmpeg) probeHLS(ctx context.Context, path string) (Probe, error) {
	// #nosec G204 -- operator-configured binary, fixed flags; path is a playlist the worker wrote in its own work dir
	cmd := exec.CommandContext(ctx, f.bin(f.FFprobePath, "ffprobe"), "-v", "error",
		"-protocol_whitelist", "file", "-format_whitelist", "hls,mpegts", "-f", "hls",
		"-show_entries", "format=duration:stream=codec_type,width,height", "-of", "json", path)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Probe{}, ctx.Err()
		}
		return Probe{}, fmt.Errorf("%w: %s", ErrUnreadable, firstLine(stderr.String()))
	}
	var j probeJSON
	if err := json.Unmarshal(out.Bytes(), &j); err != nil {
		return Probe{}, err
	}
	d, err := strconv.ParseFloat(j.Format.Duration, 64)
	if err != nil || d <= 0 {
		return Probe{}, fmt.Errorf("%w: no duration", ErrUnreadable)
	}
	p := Probe{Format: "hls", DurationMS: int32(d * 1000)}
	video := false
	for _, s := range j.Streams {
		switch s.Type {
		case "video":
			video, p.Width, p.Height = true, s.Width, s.Height
		case "audio":
			p.HasAudio = true
		}
	}
	if !video {
		return Probe{}, fmt.Errorf("%w: no video stream", ErrUnreadable)
	}
	return p, nil
}
