package media

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
)

func TestParseClamd(t *testing.T) {
	for _, c := range []struct {
		in       string
		infected bool
		sig      string
		err      bool
	}{
		{"stream: OK", false, "", false},
		{"stream: Eicar-Test-Signature FOUND", true, "Eicar-Test-Signature", false},
		{"INSTREAM size limit exceeded. ERROR", false, "", true},
		{"stream: Can't allocate memory ERROR", false, "", true},
	} {
		v, err := parseClamd(c.in)
		if (err != nil) != c.err || v.Infected != c.infected || v.Signature != c.sig {
			t.Errorf("parseClamd(%q) = %+v, %v", c.in, v, err)
		}
	}
}

// fakeClamd answers one INSTREAM, flagging streams that contain "EICAR".
func fakeClamd(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				cmd := make([]byte, len("zINSTREAM\x00"))
				if _, err := io.ReadFull(c, cmd); err != nil || string(cmd) != "zINSTREAM\x00" {
					return
				}
				var data []byte
				for {
					var n [4]byte
					if _, err := io.ReadFull(c, n[:]); err != nil {
						return
					}
					size := binary.BigEndian.Uint32(n[:])
					if size == 0 {
						break
					}
					chunk := make([]byte, size)
					if _, err := io.ReadFull(c, chunk); err != nil {
						return
					}
					data = append(data, chunk...)
				}
				if strings.Contains(string(data), "EICAR") {
					c.Write([]byte("stream: Eicar-Test-Signature FOUND\x00"))
				} else {
					c.Write([]byte("stream: OK\x00"))
				}
			}(c)
		}
	}()
	return l.Addr().String()
}

func TestClamdScan(t *testing.T) {
	c := Clamd{Addr: fakeClamd(t)}
	v, err := c.Scan(context.Background(), strings.NewReader(strings.Repeat("x", 200<<10)))
	if err != nil || v.Infected {
		t.Fatalf("clean = %+v, %v", v, err)
	}
	v, err = c.Scan(context.Background(), strings.NewReader("prefix EICAR suffix"))
	if err != nil || !v.Infected || v.Signature != "Eicar-Test-Signature" {
		t.Fatalf("infected = %+v, %v", v, err)
	}
}

func TestParseProbe(t *testing.T) {
	p, err := parseProbe([]byte(`{"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration":"4.020000"},
		"streams":[{"codec_type":"video","width":1920,"height":1080,"side_data_list":[{"rotation":-90}]},{"codec_type":"audio"}]}`))
	if err != nil || p.Format != "mov" || p.DurationMS != 4020 || p.Width != 1080 || p.Height != 1920 || !p.HasAudio {
		t.Fatalf("probe = %+v, %v", p, err)
	}
	for _, bad := range []string{
		`{"format":{"format_name":"hls"},"streams":[{"codec_type":"video","width":10,"height":10}]}`,
		`{"format":{"format_name":"matroska,webm"},"streams":[{"codec_type":"audio"}]}`,
		`not json`,
	} {
		if _, err := parseProbe([]byte(bad)); !errors.Is(err, ErrUnreadable) {
			t.Errorf("parseProbe(%s) err = %v, want ErrUnreadable", bad, err)
		}
	}
}

func TestScaled(t *testing.T) {
	for _, c := range []struct{ w, h, target, ww, wh int32 }{
		{720, 1280, 360, 360, 640},
		{1920, 1080, 720, 1280, 720},
		{1080, 1080, 360, 360, 360},
		{639, 359, 358, 636, 358},
	} {
		if w, h := scaled(c.w, c.h, c.target); w != c.ww || h != c.wh {
			t.Errorf("scaled(%d,%d,%d) = %d,%d want %d,%d", c.w, c.h, c.target, w, h, c.ww, c.wh)
		}
	}
}

// TestFFmpegTranscode runs the real binaries on a 2-second clip. CI
// installs FFmpeg; elsewhere the test needs it on PATH.
func TestFFmpegTranscode(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg is required in CI")
		}
		t.Skip("ffmpeg not installed")
	}
	ctx := context.Background()
	f := FFmpeg{}
	p, err := f.Probe(ctx, "testdata/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 720 || p.Height != 1280 || p.DurationMS < 1900 || !p.HasAudio {
		t.Fatalf("probe = %+v", p)
	}
	dir := t.TempDir()
	out, err := f.Transcode(ctx, "testdata/clip.mp4", p, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Renditions) != 2 || out.Width != 720 || out.Height != 1280 {
		t.Fatalf("output = %+v", out)
	}
	if !out.Audio {
		t.Fatal("no audio.m4a for a clip with sound")
	}
	// The sound goes under another video, looped to its length.
	dubbed, dp, err := f.Dub(ctx, "testdata/clip.mp4", p, filepath.Join(dir, "audio.m4a"), t.TempDir())
	if err != nil || !dp.HasAudio || dp.DurationMS < 1900 || dp.DurationMS > 2300 {
		t.Fatalf("dub %s: %+v %v", dubbed, dp, err)
	}
	for _, f := range []string{"master.m3u8", "thumb.jpg", "audio.m4a", "720p/index.m3u8", "360p/index.m3u8", "360p/seg_0000.ts"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	master, _ := os.ReadFile(filepath.Join(dir, "master.m3u8"))
	if !strings.Contains(string(master), "RESOLUTION=360x640") || !strings.Contains(string(master), "720p/index.m3u8") {
		t.Fatalf("master playlist:\n%s", master)
	}

	// A 1080p source gets the 1080p rung too; nothing is upscaled.
	hd := filepath.Join(dir, "hd.mp4")
	// #nosec G204 -- fixed test arguments
	if b, err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc2=size=1080x1920:rate=30:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", hd).CombinedOutput(); err != nil {
		t.Fatalf("make 1080p clip: %v %s", err, b)
	}
	hp, err := f.Probe(ctx, hd)
	if err != nil {
		t.Fatal(err)
	}
	hdOut, err := f.Transcode(ctx, hd, hp, filepath.Join(dir, "hd"))
	if err != nil {
		t.Fatal(err)
	}
	if len(hdOut.Renditions) != 3 || hdOut.Renditions[0].Name != "1080p" || hdOut.Width != 1080 || hdOut.Height != 1920 {
		t.Fatalf("1080p output = %+v", hdOut)
	}
	if hm, _ := os.ReadFile(filepath.Join(dir, "hd", "master.m3u8")); !strings.Contains(string(hm), "RESOLUTION=1080x1920") {
		t.Fatalf("1080p master playlist:\n%s", hm)
	}

	// Not a video, and a playlist pretending to be one, are refused.
	junk := filepath.Join(dir, "junk.mp4")
	os.WriteFile(junk, []byte(strings.Repeat("not a video ", 100)), 0o600)
	if _, err := f.Probe(ctx, junk); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("junk probe err = %v", err)
	}
	playlist := filepath.Join(dir, "evil.mp4")
	os.WriteFile(playlist, []byte("#EXTM3U\n#EXTINF:1,\nfile:///etc/passwd\n"), 0o600)
	if _, err := f.Probe(ctx, playlist); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("playlist probe err = %v", err)
	}
}

type fakeStore struct {
	objects map[string]string // bucket/key -> local path or content marker
	put     []string
	moved   []string
	removed []string
}

func (s *fakeStore) FGet(_ context.Context, bucket, key, path string) error {
	src, ok := s.objects[bucket+"/"+key]
	if !ok {
		return storage.ErrNotFound
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
func (s *fakeStore) FPut(_ context.Context, bucket, key, _, _ string) error {
	s.put = append(s.put, bucket+"/"+key)
	return nil
}
func (s *fakeStore) Move(_ context.Context, sb, sk, db, dk string) error {
	s.moved = append(s.moved, sb+"/"+sk+" -> "+db+"/"+dk)
	delete(s.objects, sb+"/"+sk)
	return nil
}
func (s *fakeStore) MovePrefix(_ context.Context, bucket, from, to string) error {
	s.moved = append(s.moved, bucket+"/"+from+" -> "+to)
	return nil
}
func (s *fakeStore) RemovePrefix(_ context.Context, bucket, prefix string) error {
	s.removed = append(s.removed, bucket+"/"+prefix)
	return nil
}
func (s *fakeStore) Remove(_ context.Context, bucket, key string) error {
	s.removed = append(s.removed, bucket+"/"+key)
	return nil
}

type fakeTranscoder struct {
	err     error
	ms      int32 // duration; default 2000
	bakes   *[]Look
	bakeErr error
	src     *string // last Transcode source
	dubs    *[]string
}

func (f fakeTranscoder) Probe(context.Context, string) (Probe, error) {
	if f.err != nil {
		return Probe{}, f.err
	}
	ms := f.ms
	if ms == 0 {
		ms = 2000
	}
	return Probe{Format: "mov", DurationMS: ms, Width: 720, Height: 1280}, nil
}
func (f fakeTranscoder) Transcode(_ context.Context, src string, _ Probe, dir string) (Output, error) {
	if f.src != nil {
		*f.src = src
	}
	os.MkdirAll(filepath.Join(dir, "360p"), 0o750)
	os.WriteFile(filepath.Join(dir, "master.m3u8"), []byte("#EXTM3U"), 0o600)
	os.WriteFile(filepath.Join(dir, "360p", "index.m3u8"), []byte("#EXTM3U"), 0o600)
	return Output{Renditions: Ladder[len(Ladder)-1:], Width: 360, Height: 640}, nil
}

func (f fakeTranscoder) Bake(_ context.Context, _ string, p Probe, l Look, dir string) (string, Probe, error) {
	if f.bakes != nil {
		*f.bakes = append(*f.bakes, l)
	}
	if f.bakeErr != nil {
		return "", Probe{}, f.bakeErr
	}
	return filepath.Join(dir, "baked.mkv"), p, nil
}

func (f fakeTranscoder) Dub(_ context.Context, _ string, p Probe, sound, dir string) (string, Probe, error) {
	if f.dubs != nil {
		*f.dubs = append(*f.dubs, sound)
	}
	return filepath.Join(dir, "dubbed.mkv"), p, nil
}

type sent struct {
	subject string
	id      uuid.UUID
	payload any
}

func newWorker(t *testing.T, content string, tr Transcoder) (*Worker, *fakeStore, *[]sent, uuid.UUID) {
	t.Helper()
	id := uuid.New()
	src := filepath.Join(t.TempDir(), "upload")
	os.WriteFile(src, []byte(content), 0o600)
	st := &fakeStore{objects: map[string]string{"quarantine/videos/" + id.String() + "/original": src}}
	var out []sent
	w := &Worker{
		Store: st, Scanner: Clamd{Addr: fakeClamd(t)}, Transcoder: tr, WorkDir: t.TempDir(),
		Buckets: Buckets{Quarantine: "quarantine", Media: "media", Originals: "originals", Restricted: "restricted"},
		Publish: func(_ context.Context, subject string, mid uuid.UUID, payload any) error {
			out = append(out, sent{subject, mid, payload})
			return nil
		},
	}
	return w, st, &out, id
}

func uploadedEvent(id uuid.UUID) []byte {
	return []byte(`{"video_id":"` + id.String() + `","object_key":"videos/` + id.String() + `/original","content_type":"video/mp4","media_token":"0123456789abcdef0123456789abcdef"}`)
}

func TestWorkerPublishesCleanVideo(t *testing.T) {
	w, st, out, id := newWorker(t, "clean video bytes", fakeTranscoder{})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil {
		t.Fatal(err)
	}
	prefix := "videos/" + id.String() + "/0123456789abcdef0123456789abcdef"
	if len(*out) != 1 || (*out)[0].subject != events.SubjectMediaTranscoded || (*out)[0].id != events.ResultID(id, events.SubjectMediaTranscoded) {
		t.Fatalf("sent = %+v", *out)
	}
	if r := (*out)[0].payload.(events.MediaTranscoded); r.Prefix != prefix || r.DurationMS != 2000 || r.Width != 360 {
		t.Fatalf("result = %+v", r)
	}
	if strings.Join(st.put, " ") != "media/"+prefix+"/360p/index.m3u8 media/"+prefix+"/master.m3u8" {
		t.Fatalf("put = %v", st.put)
	}
	if len(st.moved) != 1 || !strings.HasSuffix(st.moved[0], "-> originals/videos/"+id.String()+"/original") {
		t.Fatalf("moved = %v", st.moved)
	}
	// Redelivered after the original left quarantine: nothing more happens.
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil || len(*out) != 1 {
		t.Fatalf("redelivery: err %v, sent %d", err, len(*out))
	}
}

func TestWorkerRejectsInfectedAndUnreadable(t *testing.T) {
	w, st, out, id := newWorker(t, "X5O EICAR test", fakeTranscoder{})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil {
		t.Fatal(err)
	}
	if len(*out) != 1 || (*out)[0].payload.(events.MediaRejected).Reason != events.RejectInfected || len(st.put) != 0 {
		t.Fatalf("infected: sent %+v put %v", *out, st.put)
	}
	if !strings.HasSuffix(st.moved[0], "-> restricted/videos/"+id.String()+"/original") {
		t.Fatalf("moved = %v", st.moved)
	}

	w, st, out, id = newWorker(t, "clean but junk", fakeTranscoder{err: ErrUnreadable})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil {
		t.Fatal(err)
	}
	if len(*out) != 1 || (*out)[0].payload.(events.MediaRejected).Reason != events.RejectUnreadable {
		t.Fatalf("unreadable: sent %+v", *out)
	}
}

func TestWorkerRejectsTooLong(t *testing.T) {
	w, st, out, id := newWorker(t, "clean but long", fakeTranscoder{ms: int32((DefaultMaxDuration + time.Second) / time.Millisecond)})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil {
		t.Fatal(err)
	}
	if len(*out) != 1 || (*out)[0].payload.(events.MediaRejected).Reason != events.RejectTooLong || len(st.put) != 0 {
		t.Fatalf("too long: sent %+v put %v", *out, st.put)
	}
	if !strings.HasSuffix(st.moved[0], "-> restricted/videos/"+id.String()+"/original") {
		t.Fatalf("moved = %v", st.moved)
	}
	// Exactly the limit is allowed.
	w, _, out, id = newWorker(t, "clean", fakeTranscoder{ms: int32(DefaultMaxDuration / time.Millisecond)})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("at the limit: err %v sent %+v", err, *out)
	}
}

func TestProbeSaturatesHugeDurations(t *testing.T) {
	p, err := parseProbe([]byte(`{"format":{"format_name":"mov,mp4,m4a,3gp,3g2,mj2","duration":"99999999999"},
		"streams":[{"codec_type":"video","width":720,"height":1280}]}`))
	if err != nil || p.DurationMS != math.MaxInt32 {
		t.Fatalf("duration %d, err %v", p.DurationMS, err)
	}
}

func TestWorkerRetriesTransientFailures(t *testing.T) {
	w, _, out, id := newWorker(t, "clean", fakeTranscoder{err: errors.New("disk full")})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err == nil || len(*out) != 0 {
		t.Fatalf("err %v, sent %d", err, len(*out))
	}
	w.Scanner = Clamd{Addr: "127.0.0.1:1"} // clamd down
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err == nil {
		t.Fatal("scan failure not retried")
	}
}

func TestWorkerHidesAndRestoresServedFiles(t *testing.T) {
	w, st, _, id := newWorker(t, "x", fakeTranscoder{})
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoRemoved, []byte(`{"video_id":"`+id.String()+`"}`)); err != nil {
		t.Fatal(err)
	}
	// An appeal brings the video back.
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoRestored, []byte(`{"video_id":"`+id.String()+`"}`)); err != nil {
		t.Fatal(err)
	}
	served, hidden := "videos/"+id.String()+"/", "removed/"+id.String()+"/"
	if want := []string{"media/" + served + " -> " + hidden, "media/" + hidden + " -> " + served}; !slices.Equal(st.moved, want) || len(st.removed) != 0 {
		t.Fatalf("moved = %v, want %v; removed = %v", st.moved, want, st.removed)
	}
	// The purge, 30 days after the creator deleted it, takes the original too.
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoRemoved, []byte(`{"video_id":"`+id.String()+`","purge":true}`)); err != nil {
		t.Fatal(err)
	}
	if want := []string{"media/" + served, "media/" + hidden, "originals/videos/" + id.String() + "/original"}; !slices.Equal(st.removed, want) {
		t.Fatalf("purged = %v, want %v", st.removed, want)
	}
	// A bad token or key is skipped, never processed.
	bad := []byte(`{"video_id":"` + id.String() + `","object_key":"../x","media_token":"zz"}`)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, bad); err != nil {
		t.Fatal(err)
	}
}

func TestWorkerBakesLook(t *testing.T) {
	var bakes []Look
	var src string
	w, _, out, id := newWorker(t, "clean video bytes", fakeTranscoder{bakes: &bakes, src: &src})
	body := strings.Replace(string(uploadedEvent(id)), `}`, `,"look":{"filter":"golden","strength":0.5,"effect":"glow"}}`, 1)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if len(bakes) != 1 || bakes[0].Filter != "golden" || *bakes[0].Strength != 0.5 || bakes[0].Effect != "glow" {
		t.Fatalf("bakes = %+v", bakes)
	}
	if !strings.HasSuffix(src, "baked.mkv") || len(*out) != 1 || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("transcoded %q, sent %+v", src, *out)
	}

	// No look, or a neutral one: no bake.
	bakes = nil
	w, _, _, id = newWorker(t, "clean video bytes", fakeTranscoder{bakes: &bakes, src: &src})
	body = strings.Replace(string(uploadedEvent(id)), `}`, `,"look":{"filter":"unknown"}}`, 1)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, []byte(body)); err != nil || len(bakes) != 0 {
		t.Fatalf("neutral look baked: %v %+v", err, bakes)
	}

	// A failed bake still publishes the original.
	w, _, out, id = newWorker(t, "clean video bytes", fakeTranscoder{bakeErr: ErrUnreadable, src: &src})
	body = strings.Replace(string(uploadedEvent(id)), `}`, `,"look":{"effect":"mirror"}}`, 1)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(src, "baked.mkv") || len(*out) != 1 || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("after failed bake: transcoded %q, sent %+v", src, *out)
	}
}

func TestWorkerDubsPickedSound(t *testing.T) {
	var dubs []string
	var src string
	w, st, out, id := newWorker(t, "clean video bytes", fakeTranscoder{dubs: &dubs, src: &src})
	key := "videos/" + uuid.NewString() + "/0123456789abcdef0123456789abcdef/audio.m4a"
	sound := filepath.Join(t.TempDir(), "a.m4a")
	os.WriteFile(sound, []byte("aac"), 0o600)
	st.objects["media/"+key] = sound
	body := strings.Replace(string(uploadedEvent(id)), `}`, `,"sound":{"audio_key":"`+key+`"}}`, 1)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if len(dubs) != 1 || !strings.HasSuffix(src, "dubbed.mkv") || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("dubs %v, transcoded %q, sent %+v", dubs, src, *out)
	}
	// A key outside a media folder is refused; the recording is kept.
	dubs = nil
	w, _, out, id = newWorker(t, "clean video bytes", fakeTranscoder{dubs: &dubs, src: &src})
	body = strings.Replace(string(uploadedEvent(id)), `}`, `,"sound":{"audio_key":"../../etc/passwd"}}`, 1)
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if len(dubs) != 0 || strings.HasSuffix(src, "dubbed.mkv") || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("bad key: dubs %v, transcoded %q", dubs, src)
	}
}
