#!/bin/bash
# Makes the demo build's sample clips: 540x960, 6 s, animated gradient + title.
set -e
out=$1; mkdir -p "$out"
font=/usr/share/fonts/opentype/inter/InterDisplay-Bold.otf
i=0
while IFS='|' read -r word c0 c1 c2 freq; do
  f="$out/clip$i.mp4"
  ffmpeg -nostdin -loglevel error -y -f lavfi -i "gradients=s=540x960:d=6:r=30:speed=0.015:c0=$c0:c1=$c1:c2=$c2:n=3:type=radial" \
    -f lavfi -i "sine=frequency=$freq:duration=6,volume=0.08" \
    -vf "drawbox=y=ih*0.62:w=iw:h=170:color=black@0.25:t=fill,drawtext=fontfile=$font:text='$word':fontcolor=white:fontsize=72:x=(w-tw)/2:y=h*0.62+30+6*sin(t*2),drawtext=fontfile=$font:text='loop demo':fontcolor=white@0.7:fontsize=28:x=(w-tw)/2:y=h*0.62+120" \
    -shortest -c:v libx264 -profile:v main -preset veryfast -b:v 450k -maxrate 600k -bufsize 900k -pix_fmt yuv420p -c:a aac -b:a 48k -movflags +faststart "$f"
  ffmpeg -nostdin -loglevel error -y -ss 2 -i "$f" -frames:v 1 -vf scale=270:480 -q:v 5 "$out/thumb$i.jpg"
  i=$((i+1))
done <<'LIST'
city walk|0xff7a45|0x2b1d5e|0xffc857|262
flatbread|0xf2a65a|0x7a2e12|0xfff1c1|294
kickflip|0x3ddc97|0x0b3d2e|0x46b1ff|330
watercolour|0x7ec8e3|0x2a3a8f|0xf4b6c2|349
plant shelf|0x58b368|0x103b22|0xd4f28a|392
night train|0x1d2b64|0x0a0a1a|0xf8cdda|220
coffee time|0x8b4513|0x2b140a|0xf5deb3|247
golden hour|0xffb347|0x8e2de2|0xffe29f|277
LIST
ls -la "$out"; du -sh "$out"
