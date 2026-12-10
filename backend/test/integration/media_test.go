package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// uploadedVideo starts and completes an upload and returns the video and
// its media token, as media-worker would read it from video.uploaded.
func uploadedVideo(t *testing.T, creator *user) (uuid.UUID, string) {
	t.Helper()
	tk := startUpload(t, creator, 2048)
	objects.put("videos/"+tk.VideoId.String()+"/original", 2048)
	expect(t, do(t, req{method: "POST", path: fmt.Sprintf("/v1/videos/%s/complete", tk.VideoId), as: creator}), 202)
	var payload []byte
	if err := pool.QueryRow(context.Background(),
		`SELECT payload FROM platform.outbox WHERE subject = 'video.uploaded' AND payload->>'video_id' = $1`, tk.VideoId.String()).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var e struct {
		MediaToken string `json:"media_token"`
	}
	if err := json.Unmarshal(payload, &e); err != nil || len(e.MediaToken) != 32 {
		t.Fatalf("video.uploaded payload %s", payload)
	}
	return tk.VideoId, e.MediaToken
}

// mediaResult publishes a media-worker result the way the worker does.
func mediaResult(t *testing.T, subject string, videoID uuid.UUID, payload any) {
	t.Helper()
	body, _ := json.Marshal(payload)
	msg := &nats.Msg{Subject: events.SubjectPrefix + subject, Data: body, Header: nats.Header{}}
	msg.Header.Set(jetstream.MsgIDHeader, uuid.NewString())
	if _, err := jetStream.PublishMsg(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
}

func getVideo(t *testing.T, as *user, id uuid.UUID) (int, api.Video) {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/videos/" + id.String(), as: as})
	var v api.Video
	if r.Status == 200 {
		r.json(t, &v)
	}
	return r.Status, v
}

func TestMediaPipelinePublishesTranscodedVideo(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	id, token := uploadedVideo(t, &creator)

	// A result naming another folder is ignored.
	mediaResult(t, events.SubjectMediaTranscoded, id, events.MediaTranscoded{VideoID: id, Prefix: "videos/" + id.String() + "/" + "ffffffffffffffffffffffffffffffff", DurationMS: 1})
	prefix := "videos/" + id.String() + "/" + token
	mediaResult(t, events.SubjectMediaTranscoded, id, events.MediaTranscoded{VideoID: id, Prefix: prefix, DurationMS: 4020, Width: 720, Height: 1280})
	eventually(t, "video published", func() bool { s, _ := getVideo(t, &viewer, id); return s == 200 })

	_, v := getVideo(t, &viewer, id)
	want := mediaBase + "/" + prefix + "/"
	if v.State != api.VideoStatePublished || v.Playback == nil || v.Playback.HlsUrl != want+"master.m3u8" ||
		v.Playback.ThumbnailUrl != want+"thumb.jpg" || v.Playback.DurationMs != 4020 || *v.Playback.Width != 720 {
		t.Fatalf("video = %+v playback %+v", v, v.Playback)
	}
	if n := outboxCount(t, "video.published", "video_id", id.String()); n != 1 {
		t.Fatalf("video.published events = %d, want 1", n)
	}
	// A repeated result changes nothing.
	mediaResult(t, events.SubjectMediaTranscoded, id, events.MediaTranscoded{VideoID: id, Prefix: prefix, DurationMS: 1})
	mediaResult(t, events.SubjectMediaRejected, id, events.MediaRejected{VideoID: id, Reason: events.RejectInfected})
	// One consumer handles results in order, so once a later result has
	// been applied the repeats have been too.
	marker, _ := uploadedVideo(t, &creator)
	mediaResult(t, events.SubjectMediaRejected, marker, events.MediaRejected{VideoID: marker, Reason: events.RejectUnreadable})
	eventually(t, "later result applied", func() bool { _, v := getVideo(t, &creator, marker); return v.State == api.VideoStateRejected })
	if n := outboxCount(t, "video.published", "video_id", id.String()); n != 1 {
		t.Fatalf("video.published events after repeats = %d, want 1", n)
	}
	if _, v := getVideo(t, &viewer, id); v.State != api.VideoStatePublished || v.Playback.DurationMs != 4020 {
		t.Fatalf("after repeats: %+v", v)
	}
}

func TestMediaPipelineRejectsUpload(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	id, _ := uploadedVideo(t, &creator)
	mediaResult(t, events.SubjectMediaRejected, id, events.MediaRejected{VideoID: id, Reason: events.RejectInfected})
	eventually(t, "video rejected", func() bool { _, v := getVideo(t, &creator, id); return v.State == api.VideoStateRejected })
	_, v := getVideo(t, &creator, id)
	if v.RejectReason == nil || *v.RejectReason != api.Infected || v.Playback != nil {
		t.Fatalf("video = %+v", v)
	}
	if s, _ := getVideo(t, &viewer, id); s != 404 {
		t.Fatalf("viewer sees a rejected video: %d", s)
	}
	eventually(t, "creator notified", func() bool {
		for _, n := range notificationsOf(t, &creator).Items {
			if n.Kind == api.NotificationKindUploadRejected && n.VideoId != nil && *n.VideoId == id && n.Status == "infected" {
				return true
			}
		}
		return false
	})
}
