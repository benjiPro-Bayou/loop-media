package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/safety"
)

// Subjects the worker consumes.
var Subjects = []string{events.SubjectVideoUploaded, events.SubjectVideoRemoved, events.SubjectVideoRestored}

// Store is the object storage the worker needs.
type Store interface {
	FGet(ctx context.Context, bucket, key, path string) error
	FPut(ctx context.Context, bucket, key, path, contentType string) error
	Move(ctx context.Context, srcBucket, srcKey, dstBucket, dstKey string) error
	// MovePrefix moves every object under a folder to another one.
	MovePrefix(ctx context.Context, bucket, from, to string) error
	RemovePrefix(ctx context.Context, bucket, prefix string) error
	Remove(ctx context.Context, bucket, key string) error
}

// Transcoder probes and transcodes a local file.
type Transcoder interface {
	Probe(ctx context.Context, path string) (Probe, error)
	Transcode(ctx context.Context, src string, p Probe, dir string) (Output, error)
	// Bake applies a camera look (ADR 0039); a neutral look returns src.
	Bake(ctx context.Context, src string, p Probe, look Look, dir string) (string, Probe, error)
	// Dub replaces the audio with a sound file (ADR 0041).
	Dub(ctx context.Context, src string, p Probe, sound, dir string) (string, Probe, error)
}

// Publisher sends a result to JetStream with a fixed message ID.
type Publisher func(ctx context.Context, subject string, id uuid.UUID, payload any) error

// JetStreamPublisher publishes to the LOOP stream as loop.<subject>.
func JetStreamPublisher(js jetstream.JetStream) Publisher {
	return func(ctx context.Context, subject string, id uuid.UUID, payload any) error {
		body, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		msg := &nats.Msg{Subject: events.SubjectPrefix + subject, Data: body, Header: nats.Header{}}
		msg.Header.Set(jetstream.MsgIDHeader, id.String())
		events.InjectTrace(ctx, msg.Header)
		_, err = js.PublishMsg(ctx, msg)
		return err
	}
}

// Buckets the worker reads and writes.
type Buckets struct {
	Quarantine string // uploads land here, unscanned
	Media      string // HLS and thumbnails, served read-only to clients
	Originals  string // clean originals, kept for re-transcoding
	Restricted string // infected files, for investigation only
}

// Worker handles video.uploaded (scan, transcode, report) and
// video.removed and video.restored (hide the served files, and put them
// back).
type Worker struct {
	Store      Store
	Scanner    Scanner
	Transcoder Transcoder
	Publish    Publisher
	Buckets    Buckets
	WorkDir    string        // scratch space; each job uses its own folder
	JobTimeout time.Duration // default 30 minutes
	// HashList, when set, blocks uploads that match known child sexual
	// abuse hashes (ADR 0054): MD5 of the file and PDQ of sampled frames.
	HashList *safety.List
	// Classifier, when set, scores sampled frames (ADR 0057); the scores
	// go with media.transcoded and core-api applies the policy.
	Classifier safety.Classifier
	// MaxDuration rejects longer videos (too_long); default 10 minutes
	// (OQ-M2). Checked before transcoding.
	MaxDuration time.Duration
}

// DefaultMaxDuration is the longest video the worker publishes.
const DefaultMaxDuration = 10 * time.Minute

type uploaded struct {
	VideoID     uuid.UUID `json:"video_id"`
	ObjectKey   string    `json:"object_key"`
	ContentType string    `json:"content_type"`
	MediaToken  string    `json:"media_token"`
	Purge       bool      `json:"purge,omitempty"` // video.removed: delete the original too (ADR 0062)
	Look        *Look     `json:"look,omitempty"`
	CoverMS     int32     `json:"cover_ms,omitempty"` // thumbnail frame (ADR 0045)
	Edit        *Edit     `json:"edit,omitempty"`     // Edit screen and camera (ADR 0046)
	Remix       *Remix    `json:"remix,omitempty"`    // Duet or Stitch (ADR 0047)
	// Sound is a picked sound whose audio replaces the recording.
	Sound *struct {
		AudioKey string `json:"audio_key"`
	} `json:"sound,omitempty"`
}

var token = regexp.MustCompile(`^[0-9a-f]{32}$`)

// soundKey is the only shape of key a sound's audio may have: an
// audio.m4a this worker wrote into another video's media folder.
var soundKey = regexp.MustCompile(`^videos/[0-9a-f-]{36}/[0-9a-f]{32}/audio\.m4a$`)

// Handle is the events.Handler for the worker's consumer. A returned
// error is retried; a bad file is reported as media.rejected, not retried.
func (w *Worker) Handle(ctx context.Context, _ uuid.UUID, subject string, body []byte) error {
	var e uploaded
	if err := json.Unmarshal(body, &e); err != nil || e.VideoID == uuid.Nil {
		return nil // malformed: skip
	}
	switch subject {
	case events.SubjectVideoUploaded:
		if !token.MatchString(e.MediaToken) || e.ObjectKey != "videos/"+e.VideoID.String()+"/original" {
			slog.Error("video.uploaded without a valid media token or key; skipped", "video_id", e.VideoID)
			return nil
		}
		return w.process(ctx, e)
	case events.SubjectVideoRemoved:
		served, hidden := servedAndHidden(e.VideoID)
		if !e.Purge {
			// Out of the public folder, but kept: an appeal can bring the
			// video back (ADR 0067), and a video its creator deleted is
			// purged 30 days later.
			return w.Store.MovePrefix(ctx, w.Buckets.Media, served, hidden)
		}
		for _, folder := range []string{served, hidden} {
			if err := w.Store.RemovePrefix(ctx, w.Buckets.Media, folder); err != nil {
				return err
			}
		}
		return w.Store.Remove(ctx, w.Buckets.Originals, "videos/"+e.VideoID.String()+"/original")
	case events.SubjectVideoRestored:
		served, hidden := servedAndHidden(e.VideoID)
		return w.Store.MovePrefix(ctx, w.Buckets.Media, hidden, served)
	}
	return nil
}

// servedAndHidden are a video's folders in the media bucket: anyone may
// read the first, and only this worker the second, used while the video is
// removed.
func servedAndHidden(id uuid.UUID) (served, hidden string) {
	return "videos/" + id.String() + "/", "removed/" + id.String() + "/"
}

func (w *Worker) process(ctx context.Context, e uploaded) error {
	timeout := w.JobTimeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	dir, err := os.MkdirTemp(w.WorkDir, "job-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	log := slog.With("video_id", e.VideoID)

	src := filepath.Join(dir, "original")
	switch err := w.Store.FGet(ctx, w.Buckets.Quarantine, e.ObjectKey, src); {
	case errors.Is(err, storage.ErrNotFound):
		// Already handled: the original left quarantine after a scan, so a
		// redelivery only needs the result sent again (de-duplicated).
		log.Info("original no longer in quarantine; nothing to do")
		return nil
	case err != nil:
		return fmt.Errorf("download: %w", err)
	}

	verdict, err := w.scanFile(ctx, dir, "original")
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	if verdict.Infected {
		log.Warn("upload infected; moved to restricted storage", "signature", verdict.Signature)
		if err := w.Publish(ctx, events.SubjectMediaRejected, events.ResultID(e.VideoID, events.SubjectMediaRejected),
			events.MediaRejected{VideoID: e.VideoID, Reason: events.RejectInfected}); err != nil {
			return err
		}
		return w.Store.Move(ctx, w.Buckets.Quarantine, e.ObjectKey, w.Buckets.Restricted, e.ObjectKey)
	}

	if m, ok, err := w.matchFile(dir, "original"); err != nil {
		return fmt.Errorf("hash list: %w", err)
	} else if ok {
		return w.block(ctx, e, m)
	}

	var probe Probe
	editor, _ := w.Transcoder.(Editor)
	var edit Edit
	if e.Edit != nil {
		edit = e.Edit.Clean()
	} else {
		edit = Edit{}.Clean()
	}
	switch {
	case PhotoTypes[e.ContentType] && editor != nil:
		src, probe, err = editor.RenderPhoto(ctx, src, edit, dir)
	case e.ContentType == TextType && editor != nil:
		src, probe, err = editor.RenderText(ctx, src, edit, dir)
	default:
		probe, err = w.Transcoder.Probe(ctx, src)
	}
	var frames []image.Image // for the classifier
	if err == nil {
		// Frames are matched before any edit changes them.
		m, ok, merr := w.matchFrames(ctx, src, probe, &frames)
		switch {
		case ok:
			return w.block(ctx, e, m)
		case errors.Is(merr, ErrUnreadable):
			err = merr
		case merr != nil:
			return fmt.Errorf("hash list: %w", merr)
		}
	}
	if err == nil && editor != nil && edit.Retimes() {
		// Trim, speed and voice come before a picked sound replaces the
		// audio. Like a look, an edit that fails costs only the edit.
		rt, rp, rerr := editor.Retime(ctx, src, probe, edit, dir)
		switch {
		case rerr == nil:
			src, probe = rt, rp
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			log.Warn("could not apply trim, speed or voice; publishing without them", "err", rerr)
		}
	}
	maxDur := w.MaxDuration
	if maxDur <= 0 {
		maxDur = DefaultMaxDuration
	}
	if err == nil && time.Duration(probe.DurationMS)*time.Millisecond > maxDur {
		log.Info("upload is too long", "duration_ms", probe.DurationMS, "max", maxDur)
		if err := w.Publish(ctx, events.SubjectMediaRejected, events.ResultID(e.VideoID, events.SubjectMediaRejected),
			events.MediaRejected{VideoID: e.VideoID, Reason: events.RejectTooLong}); err != nil {
			return err
		}
		return w.Store.Move(ctx, w.Buckets.Quarantine, e.ObjectKey, w.Buckets.Restricted, e.ObjectKey)
	}
	if err == nil && e.Sound != nil {
		// Like a look, a sound that fails must not cost the creator the
		// video: it is published with its recorded audio.
		dubbed, dp, derr := w.dub(ctx, src, probe, e.Sound.AudioKey, dir)
		switch {
		case derr == nil:
			src, probe = dubbed, dp
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			log.Warn("could not use the picked sound; publishing the recorded audio", "err", derr)
		}
	}
	if err == nil && e.Look != nil && !e.Look.Neutral() {
		// A look that fails to bake must not cost the creator the video:
		// the original is published without it.
		baked, bp, berr := w.Transcoder.Bake(ctx, src, probe, *e.Look, dir)
		switch {
		case berr == nil:
			src, probe = baked, bp
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			log.Warn("could not apply the camera look; publishing without it", "err", berr)
		}
	}
	if joiner, ok := w.Transcoder.(Joiner); err == nil && ok && e.Remix != nil {
		// The other video joins after the look (only the creator's side
		// carries it) and before text, so text can span both.
		r := e.Remix.clean()
		jv, jp, jerr := w.join(ctx, joiner, src, probe, r, dir)
		switch {
		case jerr == nil:
			src, probe = jv, jp
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			log.Warn("could not join the Duet or Stitch; publishing the upload on its own", "err", jerr)
		}
	}
	if err == nil && editor != nil && edit.Overlays() {
		// Text, stickers and captions go on top of the look.
		ov, op, oerr := editor.Overlay(ctx, src, probe, edit, dir)
		switch {
		case oerr == nil:
			src, probe = ov, op
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			log.Warn("could not draw text, stickers or captions; publishing without them", "err", oerr)
		}
	}
	var out Output
	if err == nil {
		probe.CoverMS = max(e.CoverMS, 0)
		out, err = w.Transcoder.Transcode(ctx, src, probe, filepath.Join(dir, "hls"))
	}
	if errors.Is(err, ErrUnreadable) {
		log.Info("upload is not a readable video", "err", err)
		if err := w.Publish(ctx, events.SubjectMediaRejected, events.ResultID(e.VideoID, events.SubjectMediaRejected),
			events.MediaRejected{VideoID: e.VideoID, Reason: events.RejectUnreadable}); err != nil {
			return err
		}
		return w.Store.Move(ctx, w.Buckets.Quarantine, e.ObjectKey, w.Buckets.Restricted, e.ObjectKey)
	}
	if err != nil {
		return fmt.Errorf("transcode: %w", err)
	}

	prefix := "videos/" + e.VideoID.String() + "/" + e.MediaToken
	if err := w.upload(ctx, filepath.Join(dir, "hls"), prefix); err != nil {
		return fmt.Errorf("upload renditions: %w", err)
	}
	if err := w.Publish(ctx, events.SubjectMediaTranscoded, events.ResultID(e.VideoID, events.SubjectMediaTranscoded),
		withLabels(transcoded(e.VideoID, prefix, probe, out), w.classify(ctx, e.VideoID, frames))); err != nil {
		return err
	}
	log.Info("video transcoded", "renditions", len(out.Renditions), "duration_ms", probe.DurationMS)
	// Last: the original leaves quarantine only once the result is sent.
	return w.Store.Move(ctx, w.Buckets.Quarantine, e.ObjectKey, w.Buckets.Originals, e.ObjectKey)
}

// FrameSampler decodes frames for hash-list matching (FFmpeg does).
type FrameSampler interface {
	SampleFrames(ctx context.Context, src string, p Probe, interval time.Duration, maxFrames int, fn func(ms int32, rgb []byte, w, h int)) error
}

// Frames matched per upload: one a second, at most two minutes' worth.
const (
	safetyInterval  = time.Second
	safetyMaxFrames = 120
)

func (w *Worker) matchFile(dir, name string) (safety.Match, bool, error) {
	if w.HashList == nil {
		return safety.Match{}, false, nil
	}
	f, err := os.Open(filepath.Join(dir, name)) // #nosec G304 -- a file this job wrote in its own work dir
	if err != nil {
		return safety.Match{}, false, err
	}
	defer f.Close()
	return w.HashList.MatchFile(f)
}

func (w *Worker) matchFrames(ctx context.Context, src string, p Probe, keep *[]image.Image) (safety.Match, bool, error) {
	sampler, ok := w.Transcoder.(FrameSampler)
	if (w.HashList == nil && w.Classifier == nil) || !ok {
		return safety.Match{}, false, nil
	}
	// Frames for the classifier: spread over the video, at most
	// MaxClassifyFrames of them.
	n := int(min(max(int64(p.DurationMS)/safetyInterval.Milliseconds(), 1), safetyMaxFrames))
	step := (n + safety.MaxClassifyFrames - 1) / safety.MaxClassifyFrames
	var hit safety.Match
	found, i := false, 0
	err := sampler.SampleFrames(ctx, src, p, safetyInterval, safetyMaxFrames, func(ms int32, rgb []byte, fw, fh int) {
		defer func() { i++ }()
		if found {
			return
		}
		if w.Classifier != nil && i%step == 0 && len(*keep) < safety.MaxClassifyFrames {
			*keep = append(*keep, safety.RGBImage(rgb, fw, fh))
		}
		if w.HashList == nil {
			return
		}
		h, q := safety.HashRGB(rgb, fw, fh)
		if q < safety.MinQuality {
			return
		}
		if m, ok := w.HashList.MatchPDQ(h); ok {
			m.FrameMS, hit, found = ms, m, true
		}
	})
	if found {
		return hit, true, nil
	}
	return safety.Match{}, false, err
}

// classify scores frames. A classifier that fails lets the video through
// unscored (logged): user reports and moderators still apply.
func (w *Worker) classify(ctx context.Context, id uuid.UUID, frames []image.Image) map[string]float64 {
	if w.Classifier == nil || len(frames) == 0 {
		return nil
	}
	scores, err := w.Classifier.Classify(ctx, frames)
	if err != nil {
		slog.Warn("classifier failed; video goes on unscored", "video_id", id, "err", err)
		return nil
	}
	return scores
}

// block keeps a matching upload out of the app: rejected without saying
// why, the original moved to restricted storage as evidence, and the
// match sent on so moderation opens a hotline case (ADR 0054).
func (w *Worker) block(ctx context.Context, e uploaded, m safety.Match) error {
	slog.Warn("upload matched a hash list; blocked", "video_id", e.VideoID, "source", m.Source, "kind", m.Kind, "distance", m.Distance)
	if err := w.Publish(ctx, events.SubjectMediaRejected, events.ResultID(e.VideoID, events.SubjectMediaRejected),
		events.MediaRejected{VideoID: e.VideoID, Reason: events.RejectBlocked,
			Match: &events.SafetyMatch{Source: m.Source, Kind: m.Kind, Distance: m.Distance, FrameMS: m.FrameMS}}); err != nil {
		return err
	}
	// Under evidence/, which the 30-day expiry rule (prefix videos/) skips:
	// the original is kept for the authorities (ADR 0054).
	return w.Store.Move(ctx, w.Buckets.Quarantine, e.ObjectKey, w.Buckets.Restricted, EvidencePrefix+e.ObjectKey)
}

// EvidencePrefix is where blocked originals are kept in restricted storage.
const EvidencePrefix = "evidence/"

func withLabels(r events.MediaTranscoded, labels map[string]float64) events.MediaTranscoded {
	r.Labels = labels
	return r
}

func transcoded(id uuid.UUID, prefix string, p Probe, o Output) events.MediaTranscoded {
	r := events.MediaTranscoded{VideoID: id, Prefix: prefix, DurationMS: p.DurationMS, Width: o.Width, Height: o.Height}
	if o.Audio {
		r.AudioKey = prefix + "/audio.m4a"
	}
	return r
}

// dub fetches a sound's audio from the media bucket and puts it under
// the video.
func (w *Worker) dub(ctx context.Context, src string, p Probe, key, dir string) (string, Probe, error) {
	if !soundKey.MatchString(key) {
		return "", Probe{}, fmt.Errorf("sound key %q refused", key)
	}
	audio := filepath.Join(dir, "sound.m4a")
	if err := w.Store.FGet(ctx, w.Buckets.Media, key, audio); err != nil {
		return "", Probe{}, fmt.Errorf("download sound: %w", err)
	}
	return w.Transcoder.Dub(ctx, src, p, audio, dir)
}

// join fetches the start of the remixed video and joins it with src.
func (w *Worker) join(ctx context.Context, j Joiner, src string, p Probe, r Remix, dir string) (string, Probe, error) {
	playlist, err := w.fetchSource(ctx, r.SourcePrefix, r.need(p), dir)
	if err != nil {
		return "", Probe{}, err
	}
	return j.Join(ctx, src, p, playlist, r, dir)
}

// upload copies every file under dir to bucket/prefix/<relative path>.
func (w *Worker) upload(ctx context.Context, dir, prefix string) error {
	return filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		return w.Store.FPut(ctx, w.Buckets.Media, prefix+"/"+filepath.ToSlash(rel), p, contentType(p))
	})
}

func contentType(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".m3u8":
		return "application/vnd.apple.mpegurl"
	case ".ts":
		return "video/mp2t"
	case ".jpg":
		return "image/jpeg"
	}
	if t := mime.TypeByExtension(filepath.Ext(p)); t != "" {
		return t
	}
	return "application/octet-stream"
}

// scanFile streams name, opened inside dir only, to the scanner.
func (w *Worker) scanFile(ctx context.Context, dir, name string) (Verdict, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return Verdict{}, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(name)
	if err != nil {
		return Verdict{}, err
	}
	defer func() { _ = f.Close() }()
	return w.Scanner.Scan(ctx, f)
}
