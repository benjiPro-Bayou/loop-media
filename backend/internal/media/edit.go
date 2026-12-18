package media

import (
	"context"
	_ "embed"
	"fmt"
	"image"
	_ "image/jpeg" // photo posts
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Editor is implemented by FFmpeg: photo and text posts and the Edit
// screen's changes (ADR 0046).
type Editor interface {
	RenderPhoto(ctx context.Context, src string, e Edit, dir string) (string, Probe, error)
	RenderText(ctx context.Context, src string, e Edit, dir string) (string, Probe, error)
	Retime(ctx context.Context, src string, p Probe, e Edit, dir string) (string, Probe, error)
	Overlay(ctx context.Context, src string, p Probe, e Edit, dir string) (string, Probe, error)
}

// Upload types of photo and text posts.
var PhotoTypes = map[string]bool{"image/jpeg": true, "image/png": true}

// TextType is the upload type of a text post.
const TextType = "text/plain"

// Edit is what the creator did in the phone's Edit screen and camera
// (ADR 0046): trim, speed, a voice effect, text, stickers and timed
// captions, plus the duration and background of photo and text posts.
// The worker applies it before the HLS ladder, so every rendition and the
// thumbnail carry it. Values outside the limits are clamped or dropped by
// Clean; times are on the edited clip's timeline (after trim and speed).
type Edit struct {
	Speed       float64   `json:"speed,omitempty"`
	TrimStartMS int       `json:"trim_start_ms,omitempty"`
	TrimEndMS   int       `json:"trim_end_ms,omitempty"`
	Voice       string    `json:"voice,omitempty"`
	Texts       []Text    `json:"texts,omitempty"`
	Stickers    []Sticker `json:"stickers,omitempty"`
	Captions    []Caption `json:"captions,omitempty"`
	// DurationMS is how long a photo or text post plays (default 6 s).
	DurationMS int `json:"duration_ms,omitempty"`
	// Background is a text post's colour (a Backgrounds name).
	Background string `json:"background,omitempty"`
}

// Text is a line of text placed on the video. X and Y are the centre as
// fractions of the frame; Size is the font height as a fraction of the
// frame height.
type Text struct {
	Text    string  `json:"text"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Size    float64 `json:"size,omitempty"`
	Color   string  `json:"color,omitempty"` // #rrggbb
	Box     bool    `json:"box,omitempty"`   // on a dark box
	StartMS int     `json:"start_ms,omitempty"`
	EndMS   int     `json:"end_ms,omitempty"`
}

// Sticker is one of the badge stickers (Stickers) placed on the video.
type Sticker struct {
	Kind  string  `json:"kind"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Scale float64 `json:"scale,omitempty"`
}

// Caption is a timed line shown at the bottom of the video.
type Caption struct {
	Text    string `json:"text"`
	StartMS int    `json:"start_ms"`
	EndMS   int    `json:"end_ms"`
}

// Limits of an edit; the API contract states the same numbers.
const (
	MinSpeed        = 0.25
	MaxSpeed        = 4
	MaxTexts        = 10
	MaxStickers     = 10
	MaxCaptions     = 50
	MaxTextRunes    = 100
	MaxCaptionRunes = 120
	MaxPostRunes    = 300 // text posts
	DefaultPostMS   = 6000
	MinPostMS       = 3000
	MaxPostMS       = 15000
)

// Voices are the voice effects.
var Voices = map[string]bool{"chipmunk": true, "deep": true, "robot": true, "echo": true, "megaphone": true}

// Stickers are the badge stickers: label, text colour, badge colour.
var Stickers = map[string][3]string{
	"wow":    {"WOW!", "0x0F0E0D", "0xC9F25D"},
	"lol":    {"LOL", "0x0F0E0D", "0xFFD84D"},
	"omg":    {"OMG", "0xFFFFFF", "0xFF6367"},
	"love":   {"LOVE IT", "0xFFFFFF", "0xFF4F8B"},
	"yum":    {"YUM", "0x0F0E0D", "0xFFB648"},
	"new":    {"NEW", "0x0F0E0D", "0xF4F2EE"},
	"hot":    {"HOT", "0xFFFFFF", "0xFF5A1F"},
	"follow": {"FOLLOW FOR MORE", "0x0F0E0D", "0xC9F25D"},
}

// Backgrounds are the text post colours: background, text.
var Backgrounds = map[string][2]string{
	"night":  {"0x1F1E1C", "0xF4F2EE"},
	"lime":   {"0xC9F25D", "0x0F0E0D"},
	"coral":  {"0xFF6367", "0x0F0E0D"},
	"sky":    {"0x4DA3FF", "0x0F0E0D"},
	"sand":   {"0xF4F2EE", "0x0F0E0D"},
	"violet": {"0x8B5CF6", "0xF4F2EE"},
}

// Clean clamps every value into its limits and drops what cannot be
// used, so a bad edit never fails a video.
func (e Edit) Clean() Edit {
	if e.Speed != 0 && (e.Speed < MinSpeed || e.Speed > MaxSpeed || math.IsNaN(e.Speed)) {
		e.Speed = 0
	}
	if math.Abs(e.Speed-1) < 0.01 {
		e.Speed = 0
	}
	e.TrimStartMS = max(e.TrimStartMS, 0)
	if e.TrimEndMS <= e.TrimStartMS {
		e.TrimEndMS = 0
	}
	if !Voices[e.Voice] {
		e.Voice = ""
	}
	var texts []Text
	for _, t := range e.Texts {
		t.Text = cleanText(t.Text, MaxTextRunes)
		if t.Text == "" || len(texts) == MaxTexts {
			continue
		}
		t.X, t.Y = unit(t.X, 0.5), unit(t.Y, 0.5)
		if t.Size < 0.02 || t.Size > 0.2 {
			t.Size = 0.06
		}
		if !hexColour(t.Color) {
			t.Color = "#FFFFFF"
		}
		t.StartMS = max(t.StartMS, 0)
		if t.EndMS <= t.StartMS {
			t.EndMS = 0
		}
		texts = append(texts, t)
	}
	e.Texts = texts
	var stickers []Sticker
	for _, s := range e.Stickers {
		if _, ok := Stickers[s.Kind]; !ok || len(stickers) == MaxStickers {
			continue
		}
		s.X, s.Y = unit(s.X, 0.5), unit(s.Y, 0.5)
		if s.Scale < 0.5 || s.Scale > 3 {
			s.Scale = 1
		}
		stickers = append(stickers, s)
	}
	e.Stickers = stickers
	var caps []Caption
	for _, c := range e.Captions {
		c.Text = cleanText(c.Text, MaxCaptionRunes)
		if c.Text == "" || c.EndMS <= c.StartMS || c.StartMS < 0 || len(caps) == MaxCaptions {
			continue
		}
		caps = append(caps, c)
	}
	e.Captions = caps
	if e.DurationMS == 0 {
		e.DurationMS = DefaultPostMS
	}
	e.DurationMS = min(max(e.DurationMS, MinPostMS), MaxPostMS)
	if _, ok := Backgrounds[e.Background]; !ok {
		e.Background = "night"
	}
	return e
}

// Retimes says whether the edit changes timing or audio.
func (e Edit) Retimes() bool {
	return e.Speed != 0 || e.TrimStartMS > 0 || e.TrimEndMS > 0 || e.Voice != ""
}

// Overlays says whether the edit draws anything on the video.
func (e Edit) Overlays() bool { return len(e.Texts)+len(e.Stickers)+len(e.Captions) > 0 }

func unit(v, def float64) float64 {
	if math.IsNaN(v) || v < 0 || v > 1 {
		return def
	}
	return v
}

func hexColour(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(s[1:], 16, 32)
	return err == nil
}

// cleanText turns control characters (newlines included) into spaces,
// collapses spaces, trims and cuts
// to n runes.
func cleanText(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > n {
		s = string([]rune(s)[:n])
	}
	return s
}

// Fonts: Noto Sans Bold for Latin, Greek and Cyrillic; Noto Sans
// Ethiopic Bold for Amharic and other Ge'ez text (SIL Open Font Licence,
// fonts/OFL.txt). The worker writes them into the job folder.
//
//go:embed fonts/NotoSans-Bold.ttf
var fontLatin []byte

//go:embed fonts/NotoSansEthiopic-Bold.ttf
var fontEthiopic []byte

func ethiopic(s string) bool {
	for _, r := range s {
		if (r >= 0x1200 && r <= 0x139F) || (r >= 0x2D80 && r <= 0x2DDF) || (r >= 0xAB00 && r <= 0xAB2F) {
			return true
		}
	}
	return false
}

// textAssets writes the fonts and one text file per drawn item into dir
// and builds drawtext filters. Text goes through textfile= with expansion
// off, so nothing the creator typed is parsed by FFmpeg.
type textAssets struct {
	dir   string
	fonts [2]string
	n     int
}

func newTextAssets(dir string) (*textAssets, error) {
	if strings.ContainsAny(dir, "'\\:,;[]= ") {
		return nil, fmt.Errorf("media: work dir %q cannot be used in a filter graph", dir)
	}
	a := &textAssets{dir: dir, fonts: [2]string{filepath.Join(dir, "latin.ttf"), filepath.Join(dir, "ethiopic.ttf")}}
	if err := os.WriteFile(a.fonts[0], fontLatin, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(a.fonts[1], fontEthiopic, 0o600); err != nil {
		return nil, err
	}
	return a, nil
}

// draw returns one drawtext filter. x and y are expressions without
// commas; extra holds further options (already safe).
func (a *textAssets) draw(text, x, y string, size int, colour, extra string) (string, error) {
	a.n++
	file := filepath.Join(a.dir, fmt.Sprintf("text%d.txt", a.n))
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		return "", err
	}
	font := a.fonts[0]
	if ethiopic(text) {
		font = a.fonts[1]
	}
	f := fmt.Sprintf("drawtext=fontfile=%s:textfile=%s:expansion=none:fontsize=%d:fontcolor=%s:x=%s:y=%s:line_spacing=%d",
		font, file, max(size, 8), colour, x, y, size/5)
	if extra != "" {
		f += ":" + extra
	}
	return f, nil
}

// drawLines draws lines centred on (x, y) (fractions of the frame), one
// drawtext per line so each line gets the font for its script. extra is
// added to every line (box, enable and so on).
func (a *textAssets) drawLines(lines []string, x, y float64, h int32, size int, colour, extra string) ([]string, error) {
	lh := float64(size) * 1.3
	top := float64(h)*y - lh*float64(len(lines))/2
	var out []string
	for i, l := range lines {
		ly := top + lh*float64(i) + (lh-float64(size))/2
		f, err := a.draw(l, "W*"+ffNum(x)+"-text_w/2", ffNum(ly), size, colour, extra)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

func ffNum(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }

func ffColour(hex string) string { return "0x" + strings.ToUpper(hex[1:]) }

func between(startMS, endMS int) string {
	if startMS == 0 && endMS == 0 {
		return ""
	}
	end := "1e9"
	if endMS > 0 {
		end = ffNum(float64(endMS) / 1000)
	}
	return fmt.Sprintf("enable='between(t,%s,%s)'", ffNum(float64(startMS)/1000), end)
}

// wrap breaks text into lines of at most n runes, at spaces where it can.
func wrap(s string, n int) []string {
	var lines []string
	var cur []rune
	for _, w := range strings.Fields(s) {
		r := []rune(w)
		for len(r) > n {
			if len(cur) > 0 {
				lines = append(lines, string(cur))
				cur = nil
			}
			lines = append(lines, string(r[:n]))
			r = r[n:]
		}
		if len(cur) > 0 && len(cur)+1+len(r) > n {
			lines = append(lines, string(cur))
			cur = nil
		}
		if len(cur) > 0 {
			cur = append(cur, ' ')
		}
		cur = append(cur, r...)
	}
	if len(cur) > 0 {
		lines = append(lines, string(cur))
	}
	return lines
}

// overlayGraph builds the drawtext chain for texts, stickers and captions
// on a w x h frame.
func (e Edit) overlayGraph(a *textAssets, w, h int32) (string, error) {
	var fs []string
	H := float64(h)
	for _, t := range e.Texts {
		size := int(t.Size * H)
		extra := "shadowcolor=black@0.6:shadowx=2:shadowy=2"
		if t.Box {
			extra = fmt.Sprintf("box=1:boxcolor=black@0.55:boxborderw=%d", max(size/3, 4))
		}
		if b := between(t.StartMS, t.EndMS); b != "" {
			extra += ":" + b
		}
		ls, err := a.drawLines(wrap(t.Text, 22), t.X, t.Y, h, size, ffColour(t.Color), extra)
		if err != nil {
			return "", err
		}
		fs = append(fs, ls...)
	}
	for _, s := range e.Stickers {
		st := Stickers[s.Kind]
		size := int(0.045 * H * s.Scale)
		f, err := a.draw(st[0], "W*"+ffNum(s.X)+"-text_w/2", "H*"+ffNum(s.Y)+"-text_h/2", size, st[1],
			fmt.Sprintf("box=1:boxcolor=%s:boxborderw=%d", st[2], max(size/2, 4)))
		if err != nil {
			return "", err
		}
		fs = append(fs, f)
	}
	for _, c := range e.Captions {
		size := int(0.038 * H)
		ls, err := a.drawLines(wrap(c.Text, 26), 0.5, 0.80, h, size, "0xFFFFFF",
			fmt.Sprintf("box=1:boxcolor=black@0.6:boxborderw=%d:%s", max(size/4, 4), between(c.StartMS, c.EndMS)))
		if err != nil {
			return "", err
		}
		fs = append(fs, ls...)
	}
	_ = w
	return strings.Join(fs, ","), nil
}

// atempo chains atempo filters (each 0.5..2) for a tempo factor.
func atempo(f float64) []string {
	var out []string
	for f > 2 {
		out = append(out, "atempo=2")
		f /= 2
	}
	for f < 0.5 {
		out = append(out, "atempo=0.5")
		f /= 0.5
	}
	if math.Abs(f-1) > 0.001 {
		out = append(out, "atempo="+ffNum(f))
	}
	return out
}

// voiceFilters returns the audio filters of a voice effect.
func voiceFilters(v string) []string {
	switch v {
	case "chipmunk":
		return []string{"aresample=44100", "asetrate=66150", "aresample=44100", "atempo=0.6667"}
	case "deep":
		return []string{"aresample=44100", "asetrate=33075", "aresample=44100", "atempo=1.3333"}
	case "robot":
		return []string{`afftfilt=real=hypot(re\,im)*cos(0):imag=hypot(re\,im)*sin(0):win_size=512:overlap=0.75`}
	case "echo":
		return []string{"aecho=0.8:0.85:120|240:0.35|0.2"}
	case "megaphone":
		return []string{"highpass=f=500", "lowpass=f=3000", "volume=1.6", "acrusher=bits=10:mix=0.3"}
	}
	return nil
}

// Retime trims, changes speed and applies the voice effect, writing
// dir/retimed.mkv. Nothing to do returns src unchanged.
func (f FFmpeg) Retime(ctx context.Context, src string, p Probe, e Edit, dir string) (string, Probe, error) {
	e = e.Clean()
	if !e.Retimes() {
		return src, p, nil
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	if e.TrimStartMS > 0 {
		args = append(args, "-ss", ffNum(float64(e.TrimStartMS)/1000))
	}
	if e.TrimEndMS > 0 {
		args = append(args, "-t", ffNum(float64(e.TrimEndMS-e.TrimStartMS)/1000))
	}
	args = append(args, "-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src, "-map", "0:v:0")
	if e.Speed != 0 {
		args = append(args, "-vf", "setpts=PTS/"+ffNum(e.Speed))
	}
	if p.HasAudio {
		af := voiceFilters(e.Voice)
		if e.Speed != 0 {
			af = append(af, atempo(e.Speed)...)
		}
		args = append(args, "-map", "0:a:0")
		if len(af) > 0 {
			args = append(args, "-af", strings.Join(af, ","))
		}
		args = append(args, "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps))
	}
	out := filepath.Join(dir, "retimed.mkv")
	args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-pix_fmt", "yuv420p", "-f", "matroska", out)
	if err := f.run(ctx, args); err != nil {
		return "", Probe{}, err
	}
	rp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, rp, nil
}

// Overlay draws the edit's texts, stickers and captions on src, writing
// dir/overlaid.mkv (audio copied). Nothing to draw returns src unchanged.
func (f FFmpeg) Overlay(ctx context.Context, src string, p Probe, e Edit, dir string) (string, Probe, error) {
	e = e.Clean()
	if !e.Overlays() {
		return src, p, nil
	}
	a, err := newTextAssets(dir)
	if err != nil {
		return "", Probe{}, err
	}
	graph, err := e.overlayGraph(a, p.Width, p.Height)
	if err != nil {
		return "", Probe{}, err
	}
	out := filepath.Join(dir, "overlaid.mkv")
	if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", allowedFormats, "-f", p.Format, "-i", src,
		"-map", "0:v:0", "-map", "0:a:0?", "-vf", graph + ",format=yuv420p",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-c:a", "copy", "-f", "matroska", out}); err != nil {
		return "", Probe{}, err
	}
	op, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, op, nil
}

// Post frames are 1080 x 1920, 30 fps, with a silent stereo track (so a
// picked sound can replace it like any other audio).
const postW, postH, postFPS = 1080, 1920, 30

// MaxPhotoPixels bounds a photo post (decoded size).
const MaxPhotoPixels = 8192 * 8192

// RenderPhoto turns a JPEG or PNG photo into a video: the photo fitted
// over a blurred copy of itself, for the edit's duration. Go decodes and
// re-encodes the photo as PNG first, so FFmpeg only reads a file this
// worker wrote. It writes dir/photo.mkv.
func (f FFmpeg) RenderPhoto(ctx context.Context, src string, e Edit, dir string) (string, Probe, error) {
	e = e.Clean()
	in, err := os.Open(src) // #nosec G304 -- the job's own download
	if err != nil {
		return "", Probe{}, err
	}
	cfg, _, err := image.DecodeConfig(in)
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > MaxPhotoPixels {
		_ = in.Close()
		return "", Probe{}, fmt.Errorf("%w: not a JPEG or PNG photo up to 8192 x 8192", ErrUnreadable)
	}
	if _, err := in.Seek(0, 0); err != nil {
		_ = in.Close()
		return "", Probe{}, err
	}
	img, _, err := image.Decode(in)
	_ = in.Close()
	if err != nil {
		return "", Probe{}, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	photo := filepath.Join(dir, "photo.png")
	pf, err := os.Create(photo) // #nosec G304 -- work dir
	if err != nil {
		return "", Probe{}, err
	}
	if err := png.Encode(pf, img); err != nil {
		_ = pf.Close()
		return "", Probe{}, err
	}
	if err := pf.Close(); err != nil {
		return "", Probe{}, err
	}
	d := ffNum(float64(e.DurationMS) / 1000)
	out := filepath.Join(dir, "photo.mkv")
	graph := fmt.Sprintf("[0:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d,boxblur=40:2,setsar=1[bg];"+
		"[0:v]scale=%d:%d:force_original_aspect_ratio=decrease,setsar=1[fg];[bg][fg]overlay=(W-w)/2:(H-h)/2,format=yuv420p[v]",
		postW, postH, postW, postH, postW, postH)
	if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-format_whitelist", "image2", "-f", "image2", "-loop", "1", "-framerate", strconv.Itoa(postFPS), "-t", d, "-i", photo,
		"-f", "lavfi", "-t", d, "-i", "anullsrc=r=44100:cl=stereo",
		"-filter_complex", graph, "-map", "[v]", "-map", "1:a:0", "-t", d,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps),
		"-f", "matroska", out}); err != nil {
		return "", Probe{}, err
	}
	rp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, rp, nil
}

// RenderText turns a text post (UTF-8, at most MaxPostRunes) into a video:
// the text centred on the edit's background colour. It writes
// dir/text.mkv.
func (f FFmpeg) RenderText(ctx context.Context, src string, e Edit, dir string) (string, Probe, error) {
	e = e.Clean()
	raw, err := os.ReadFile(src) // #nosec G304 -- the job's own download
	if err != nil {
		return "", Probe{}, err
	}
	if !utf8.Valid(raw) {
		return "", Probe{}, fmt.Errorf("%w: text post is not UTF-8", ErrUnreadable)
	}
	// Keep the creator's line breaks; clean each line.
	var lines []string
	for _, l := range strings.Split(string(raw), "\n") {
		if c := cleanText(l, MaxPostRunes); c != "" {
			lines = append(lines, wrap(c, 20)...)
		}
	}
	if len(lines) == 0 {
		return "", Probe{}, fmt.Errorf("%w: empty text post", ErrUnreadable)
	}
	if len(lines) > 14 {
		lines = lines[:14]
	}
	a, err := newTextAssets(dir)
	if err != nil {
		return "", Probe{}, err
	}
	bg := Backgrounds[e.Background]
	size := 96
	if len(lines) > 4 {
		size = max(56, 96-(len(lines)-4)*6)
	}
	draws, err := a.drawLines(lines, 0.5, 0.5, postH, size, bg[1], "")
	if err != nil {
		return "", Probe{}, err
	}
	draw := strings.Join(draws, ",")
	d := ffNum(float64(e.DurationMS) / 1000)
	out := filepath.Join(dir, "text.mkv")
	if err := f.run(ctx, []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("color=c=%s:s=%dx%d:r=%d:d=%s", bg[0], postW, postH, postFPS, d),
		"-f", "lavfi", "-t", d, "-i", "anullsrc=r=44100:cl=stereo",
		"-map", "0:v:0", "-map", "1:a:0", "-vf", draw + ",format=yuv420p", "-t", d,
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-c:a", "aac", "-b:a", fmt.Sprintf("%dk", audioKbps),
		"-f", "matroska", out}); err != nil {
		return "", Probe{}, err
	}
	rp, err := f.Probe(ctx, out)
	if err != nil {
		return "", Probe{}, err
	}
	return out, rp, nil
}
