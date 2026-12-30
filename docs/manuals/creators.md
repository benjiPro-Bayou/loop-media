# Creators and viewers

Web: http://localhost:3000 on the development stack. Mobile: the Loop app
(Expo). Both use the same account.

## Sign in

When you open a page that needs an account, you go to the Loop sign-in page. Enter your username
and password, and you return to Loop signed in. Your session renews itself while you
use the app; after a long time away you sign in again.

## Watch the feed

The home page shows published videos one at a time. Use **Next video** and
**Previous video** (or the arrow keys on the web); more videos load as you
reach the end. Select **Comments** on a video to open its page.

## Comment

On a video's page, type in **Add comment** and send. Comments are up to 500
characters in the apps, on published videos only. **Top** shows the pinned
and most liked comments first; **Oldest first** shows them in order.

- **Reply** answers a comment; **View replies** opens the thread. The heart
  likes it.
- The **...** button has the rest: edit or delete your own comment, report
  or block someone else. An edited comment shows "Edited".
- Under your own videos you can also delete any comment, pin one to the
  top, and **Send a gift**. Loop suggests your most liked comment ("Reward
  your best commenter"). A gift costs you its coins, everyone sees it on the
  comment, and its author earns from it like from a LIVE gift. Only people
  who confirmed they are 18 or older can receive one.

## Change your password

In **Settings**, under **Account**, choose **Change password**. Loop's
sign-in page asks for the new one and brings you back. If you signed up with
your phone or Google, this sets your first password. If you forgot it,
choose **Forgot password?** on the sign-in page: an email with a link
arrives, which works for 30 minutes.

## Upload a video

Web: select **Upload a video**, then **Select file**. Mobile: **Post**, then
**Select a video**.

- Accepted types: MP4, QuickTime (.mov) and WebM. Longest video: 10
  minutes. Largest file: 2 GB on the development stack (set by the
  operator).
- Add a **Description** (caption), then upload. A progress bar shows the
  upload; the file goes straight to Loop's storage.
- When it finishes, the video is **processing**. Loop scans the file for
  viruses and converts it for streaming (up to 1080p, with a thumbnail);
  then it is published and appears in
  the feed. On a brand-new account (under a day old), your first 3 videos
  are **In review** first: you can watch them, but nobody else sees them
  until a moderator has checked them, usually within a day. A file that fails the scan, or is not a supported video, is
  rejected and you get a notice in Activity.

## Edit or delete a video

Phone: open your video from **Me**, tap **Share** (or hold the video), then
**Edit** or **Delete**. Web: open the video and use the buttons under it.

- **Edit** changes the caption, who can watch, comments, and Duet and
  Stitch. The new caption is checked like a new post.
- **Delete** removes the video for everyone right away. There is no undo.

## Liked, saved, followers and blocked accounts

- **Liked** is a tab on your profile. Others see it only if you turn that
  on in **Settings, Privacy, Liked videos**.
- **Saved**: the bookmark button on your profile (phone) or the **Saved**
  tab (web). Only you see it.
- Tap **Following** or **Followers** on a profile to see the people.
- To **report or block** someone, open their profile and tap **More**.
  Blocked accounts are under **Settings, Privacy, Blocked accounts**, where
  you can unblock them.

## Repost, send and speed

- **Repost** (phone: under **Share**; web: next to the video) shows someone
  else's public video on your profile, under **Reposts**. Do it again to
  take it back.
- **Send** a video to a chat: **Share**, then **Message** on the phone, or
  **Send** on the web. Pick people you chat with or follow, and add a
  message if you like.
- **Playback speed**: hold the video on the phone, or use the **1×** button
  on the web.
- The **bell** on the profile of someone you follow tells you about each
  new video in Activity.
- The arrow on a profile shows **suggested accounts**.

**Help center** (Settings, or **Help** in the web menu) answers common
questions.

## Profile photo and username

Open **Me** (your profile on the web) and choose **Edit profile**.

- **Add photo** or **Change photo** saves at once. The middle square of
  the picture is used.
- **Username** can change once every 30 days. Nobody else can take your
  old one for 30 days. You still log in the same way as before.

## Private account

Turn on **Settings, Privacy, Private account** to choose who follows you.
Only your followers then see your videos, anywhere in Loop.

- People who tap **Follow** wait for your answer. Their request shows in
  your Activity and under **Settings, Privacy, Follow requests**, where
  you tap **Accept** or **Decline**. Declining does not tell them.
- People who followed you before stay. To take someone off, open your
  **Followers** and tap **Remove**.
- Turning the setting off accepts everyone who is waiting.

## Download your data, or close your account

These are under Settings, Account, in the app and on the web.

- **Download your data** saves one file, `loop-data.json`, with what Loop
  keeps about you. Video files are not in it.
- **Deactivate account** hides your profile, videos and comments. Nothing is
  deleted. Sign in and choose Bring my account back when you want.
- **Delete account** hides everything too, and asks for your username first.
  You have 30 days to change your mind: sign in and choose Keep my account.
  After that it is erased for good, with your unused coins and any earnings
  not paid out yet.

End your LIVE and finish your Shop orders first. If you work for Loop, ask
an administrator to remove your staff roles.

## Filters, beauty and effects

In the phone app's camera (**+**), tap **Filters**, **Beauty** or
**Effects**. The camera shows your pick live while you record, in Duet too.

- **Filters**: Vivid, Warm, Cool, Golden, Cinema, Dusk, Mint, Pastel,
  Fade, Mono, Noir and Sepia, with a strength slider.
- **Beauty**: Smooth (softens skin while keeping edges sharp), Brighten
  and Slim face (narrows the cheeks and jaw; works for up to two faces).
  Edit plays your clip without the slimming, but the posted video has it.
- **Effects**: Vignette, Film grain, RGB split, Mirror, Pixelate and
  Dreamy glow.

Change the look after recording in Edit, or give a gallery video a look
from Post, **Filters & effects**. The look stays for your next clip until
you tap **Reset**. Your posted video carries the look in every quality and
in its thumbnail. When you go LIVE from your Android phone, viewers see
the look too. If you stream from another app (OBS, or an iPhone for now),
viewers see what that app sends.

## Go LIVE

Phone: **Create**, then **LIVE**. Add a title (and a topic if you like) and
select **Go LIVE**.

On Android your camera goes LIVE straight away, with the look you chose.
Within a few seconds the screen shows **LIVE**, your time on air and how
many people are watching. **Audio** mutes your microphone, **Flip**
switches camera, and **End LIVE** stops. If the connection fails, select
**Try again**, or **Use another app** to stream from OBS instead. If the
connection drops while you are LIVE, the LIVE ends; start a new one.
Leaving the app keeps the stream going with your last picture until you
come back.

On iPhone (and with **Use another app**) Loop shows a **Server** address
and a **Stream key**. Enter both in OBS (Settings, Stream, Service: Custom) or any encoder that
supports RTMPS (the server address starts with `rtmps://`, so the stream
and its key travel encrypted) and start streaming; within a few seconds the screen shows **LIVE**, your
time on air and how many people are watching. Select **End LIVE** to stop.

- The key works for this one stream. Keep it private: anyone with it can
  stream as you until the stream ends.
- To go LIVE you need to be 18 or older (add your date of birth in
  **Settings**, **Account**), have an account at least 30 days old, and
  have no strike from the last 90 days. The LIVE screen says what is
  missing.
- Turn on **Followers only** before you start to let only your followers
  watch and chat.
- Stream straight from the phone camera with your look (filters, beauty,
  effects), or from OBS with the server and key shown.
- **LIVE battles:** while you are LIVE, tap **Start a battle**, pick
  another host who is LIVE and a length (1, 3 or 5 minutes). Once they
  accept, viewers see you side by side; the coins of gifts sent to each
  of you are the score, and the higher score wins. Gifts are paid to you
  exactly as usual.

## Gifts and earnings

Viewers can send you gifts during a LIVE stream (Rose 1 coin, Coffee 5,
Star 20, Rocket 99, Crown 299, Galaxy 999). Each coin a viewer spends gives
you one diamond, worth 0.005 USD.

- Gifts show in the stream's chat for everyone.
- Earnings wait 7 days (in case a payment is refunded), then become your
  payee balance, which Loop's finance team pays out.
- See diamonds, earnings on hold, what is ready for payout and recent gifts
  in **Studio**, **Analytics**, **Earnings** on the web.

## Watch LIVE

Phone: **LIVE** at the top of the feed opens the stream with the most
viewers. Web: **LIVE** in the menu lists everyone LIVE now. In a stream you
can follow the host, chat (up to 200 characters, 5 messages per 10 seconds)
and share the link. Video runs a few seconds behind the encoder.

## Analytics

Phone: **Profile**, then **Analytics**. Web: **Analytics** in the menu.
Pick the last 7, 28 or 60 days to see your video views, profile views,
likes, comments and new followers. Each one is compared with the period
just before. You also see daily views, where your views came from, and
your most viewed videos with their average watch time. The **LIVE** tab
lists your streams with their peak viewers.

- A view counts once per person per video every 30 minutes. Your own views,
  likes and comments are not counted. Days are in UTC.
- Audience age and locations are not available yet. Earnings are in the
  finance pages, not in analytics.

## Sell in the Shop

1. Open **Seller Center** on the web. Enter your shop name, the country you
   ship from and the currency you price in (birr or US dollars), then
   select **Apply to sell**. You must be 18 or older.
2. A moderator reviews your application. Once approved, Seller Center shows
   your **Products**.
3. Select **Add product**, fill in the details and **Save draft**. Add up
   to 8 photos (JPEG or PNG); the first is the one buyers see.
4. Select **Submit for review**. The product goes on sale once a moderator
   approves it. If it is rejected, the reason shows on the product: fix it
   and submit again.

Changing the price or stock applies at once. Changing the title,
description, category or photos of a product on sale sends it back to
review. **Take off sale** archives it.

**Orders.** In Seller Center select **Orders and returns**. Orders under
**To ship** are paid: pack them, then select **Ship** and enter the carrier
and tracking number. You can cancel a paid order before shipping, which
refunds the buyer. Under **Returns**, approve or decline a buyer's return
(declining needs a note for the buyer). When the item comes back, select
**Received: refund buyer**. Money for an order reaches your balance 7 days
after delivery, less Loop's 5% commission.

**Pin a product.** On your LIVE (phone or web) or your video page on the
web, select **Pin a product** and choose one of your products on sale.
Viewers see it as a card that opens the product. Select **Change** to pin
another one or unpin it.

## Buy in the Shop

Phone: **Discover**, then the shop icon (or **Settings**, then **Shop**).
Web: **Shop** in the side bar. Add products to your cart, then check out
one shop at a time: enter your shipping address and pay on the payment
provider's page. **My orders** shows each order's state and tracking
number. Select **I got it** when it arrives. You can cancel until the seller
ships it, and return it within 7 days of delivery for a full refund once
the seller gets it back.

## Account status and appeals

Phone: **Settings**, then **Account status**. It shows whether your
account is in good standing, your strikes in the last 90 days, videos a
moderator removed, and your appeals. Activity also tells you when a video
is removed, when your account is restricted, suspended or banned, and when
an appeal is decided; tap the message to open Account status.

A video removed for minor safety, violence or dangerous acts, or hate
speech usually adds a strike. Three strikes in 90 days suspend your
account for 7 days. If the video is restored, for example after a
successful appeal, its strike no longer counts.

Tap **Appeal** next to a removed video or on your account's standing, and
explain what we may have missed (up to 1,000 characters). A different
moderator reviews it. If they reverse the decision, the video comes back or
your account is reinstated. Each decision can be appealed once. Suspended
and banned accounts can still appeal.

## Problems

| What you see | What to do |
| --- | --- |
| The file picker will not offer the file | It is not MP4, MOV or WebM: convert it to MP4 |
| "Upload failed" with a reason about size | Trim or compress the video |
| Upload stops partway | Check the connection and upload again; the upload link lasts 15 minutes |
| "Too many requests" | Wait a minute; each user can make 300 requests a minute |
| Signed out unexpectedly | Sign in again |
| "Not allowed on Loop" when posting a caption, comment or message | The text matches a Community Guidelines safety rule, often a scam phrase or a link to a blocked site; edit it and try again |
| "Account restricted", "Account suspended" or "Account banned" | A moderator acted on your account for breaking the Community Guidelines; the message gives the reason and the end date, if any. You can appeal from **Settings**, **Account status**, and still contact support from **Settings**, **Contact support** |
