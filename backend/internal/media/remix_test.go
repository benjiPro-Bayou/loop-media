package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestPickRenditionAndSegments(t *testing.T) {
	master := "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1,RESOLUTION=1080x1920\n1080p/index.m3u8\n" +
		"#EXT-X-STREAM-INF:BANDWIDTH=1,RESOLUTION=720x1280\n720p/index.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=1,RESOLUTION=480x854\n480p/index.m3u8\n"
	if r, err := pickRendition(master); err != nil || r != "720p" {
		t.Fatalf("pick = %q, %v", r, err)
	}
	if r, _ := pickRendition("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=360x640\n360p/index.m3u8\n#EXT-X-STREAM-INF:RESOLUTION=480x854\n480p/index.m3u8\n"); r != "480p" {
		t.Fatalf("small ladder pick = %q", r)
	}
	if _, err := pickRendition("#EXTM3U\n#EXT-X-STREAM-INF:RESOLUTION=720x1280\n../../etc/index.m3u8\n"); err == nil {
		t.Fatal("path outside the prefix accepted")
	}
	segs, target, err := segments("#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4.0,\nseg_0000.ts\n#EXTINF:1.5,\nseg_0001.ts\n#EXT-X-ENDLIST\n")
	if err != nil || target != 4 || len(segs) != 2 || segs[1].sec != 1.5 {
		t.Fatalf("segments = %+v %d %v", segs, target, err)
	}
	if _, _, err := segments("#EXTM3U\n#EXT-X-TARGETDURATION:4\n#EXTINF:4.0,\nhttp://evil/x.ts\n"); err == nil {
		t.Fatal("remote segment accepted")
	}
	if r := (Remix{Kind: "stitch", StitchMS: 9000}).clean(); r.StitchMS != 5000 {
		t.Fatalf("stitch clean = %+v", r)
	}
	if r := (Remix{Kind: "x", Layout: "y"}).clean(); r.Kind != "duet" || r.Layout != "side" {
		t.Fatalf("duet clean = %+v", r)
	}
}

func TestFFmpegJoin(t *testing.T) {
	needFFmpeg(t)
	ctx := context.Background()
	f := FFmpeg{}
	p, err := f.Probe(ctx, "testdata/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	hls := t.TempDir()
	out, err := f.Transcode(ctx, "testdata/clip.mp4", p, hls)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(hls, out.Renditions[0].Name, "index.m3u8")
	keep := os.Getenv("LOOP_REMIX_STILLS") // a folder to look at the results
	for _, r := range []Remix{{Kind: "duet"}, {Kind: "duet", Layout: "stack", Swap: true}, {Kind: "duet", Layout: "react"}, {Kind: "stitch", StitchMS: 1000}} {
		dir := t.TempDir()
		got, gp, err := f.Join(ctx, "testdata/clip.mp4", p, source, r, dir)
		if err != nil {
			t.Fatalf("%+v: %v", r, err)
		}
		want := p.DurationMS
		if r.Kind == "stitch" {
			want += 1000
		}
		if gp.Width != postW || gp.Height != postH || !gp.HasAudio || gp.DurationMS < want-150 || gp.DurationMS > want+150 {
			t.Fatalf("%+v: joined = %+v, want %d ms", r, gp, want)
		}
		if keep != "" {
			_ = f.run(ctx, []string{"-nostdin", "-loglevel", "error", "-y", "-ss", "0.5", "-i", got, "-frames:v", "1", "-vf", "scale=270:-1",
				filepath.Join(keep, r.Kind+"-"+r.Layout+".jpg")})
		}
	}
}
