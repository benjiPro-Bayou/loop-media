// The help center's questions and answers (ADR 0067). They live here
// because this is the package the phone app and the web client share.
export interface HelpTopic {
  title: string;
  questions: { q: string; a: string }[];
}

export const HELP: HelpTopic[] = [
  {
    title: "Your account",
    questions: [
      { q: "How do I change my password?", a: "Open Settings, Account and choose Change password. If you signed up with your phone or Google, this sets your first password. If you forgot it, choose Forgot password? on the login page and we email you a link that works for 30 minutes." },
      { q: "How do I change my username or photo?", a: "Open your profile and choose Edit profile. You can change your username once every 30 days. You still log in the same way as before." },
      { q: "How do I make my account private?", a: "Turn on Private account in Settings, Privacy. You then choose who follows you, and only your followers see your videos." },
      { q: "How do I delete my account?", a: "Open Settings, Account and choose Delete account. Your account is hidden at once and erased after 30 days. Log in before then to keep it. To take a break instead, choose Deactivate account." },
      { q: "How do I get a copy of my data?", a: "Open Settings, Account and choose Download your data. You get one file with everything Loop keeps about you, without the videos themselves." },
    ],
  },
  {
    title: "Videos",
    questions: [
      { q: "Which videos can I upload?", a: "MP4, MOV and WebM files of up to 10 minutes. Loop checks and converts each one, so it shows up in the feed a little later. A moderator looks at a new account’s first videos before others see them." },
      { q: "Can I change a video after posting it?", a: "You can edit its caption, who can watch it, and whether people can comment, Duet or Stitch. You can also delete it, which can’t be undone." },
      { q: "What is a repost?", a: "Repost shows someone else’s public video on your profile, under Reposts. The creator stays the owner. Repost it again to take it back." },
      { q: "How do I hear about someone’s new videos?", a: "Follow them, then turn on the bell on their profile. Each new video shows up in your Activity." },
    ],
  },
  {
    title: "Comments and messages",
    questions: [
      { q: "Can I edit or delete a comment?", a: "Yes, from the menu next to your comment. An edited comment shows “Edited”. You can also delete any comment under your own videos." },
      { q: "How do I send a video to a friend?", a: "Choose Share on the video, then Message, and pick who gets it. Messages from people you don’t follow wait under Requests until you accept." },
      { q: "Someone is bothering me. What can I do?", a: "Open their profile, choose More, and report or block them. A blocked account can’t follow you, message you or comment on your videos. They aren’t told." },
    ],
  },
  {
    title: "Coins, gifts and Shop",
    questions: [
      { q: "What are coins for?", a: "Coins buy gifts. You can send gifts to creators who are LIVE, and to commenters under your own videos. You need to be 18 or older." },
      { q: "When are my earnings paid?", a: "Earnings from gifts wait 7 days, in case a payment is refunded. They then join your balance, which our finance team pays out." },
      { q: "How do I return something I bought?", a: "Open the order in My orders within 7 days of delivery and ask for a return. You are refunded once the seller has the item back." },
    ],
  },
  {
    title: "Safety",
    questions: [
      { q: "Why was my video removed?", a: "It broke our Community Guidelines. In the phone app, Settings, Account status shows the reason, and you can appeal there. A different moderator looks at it again." },
      { q: "How do I report a video or comment?", a: "Choose Report in the menu of the video, comment or profile. The person isn’t told who reported them." },
    ],
  },
];

/** The questions that hold every word of the search, by topic. */
export function searchHelp(text: string): HelpTopic[] {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  return HELP.map((t) => ({
    ...t,
    questions: t.questions.filter(({ q, a }) => words.every((w) => `${t.title} ${q} ${a}`.toLowerCase().includes(w))),
  })).filter((t) => t.questions.length);
}
