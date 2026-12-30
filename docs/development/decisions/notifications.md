# Notifications

## Problem

A home server says what happened through [ntfy](https://ntfy.sh): a backup finished, a disk is
filling up. People miss those messages on a computer. Porch can show them where they look anyway,
without becoming another place that keeps them. A message can be private, and on a server open to
everyone its topic's name is the only password to it.

How sources are written is in [`configuration.md`](../../configuration.md#notifications), and how
the card looks in [UI](ui.md#notifications).

## Decision

- **Porch shows the messages ntfy keeps, and sends and stores none.** The newest 50 of a source are
  held in memory. How long a message can be seen is ntfy's setting.
- **ntfy is asked only while someone looks**, at most every 30 s per source, and a minute after a
  failure. Sources with the same address, topics and login share one read, whoever may see them.
- **The browser gets plain text**: the title, the message, the times, the priority, the tags and the
  source's name, never the topic. A message without a title has its source's name in its place. A
  link passes only as http or https with a host and no user name, and the list shows that host whole:
  its end says whose it is.
- **The newest message is always first.** Priorities 4 and 5 get the warning mark and nothing
  else.
- **Every message has a mark**, drawn as a tile's status. The emoji many servers begin a title with
  (⚠️, 🚨, ❌, ✅) choose it, and the mark takes the emoji's place, so the card keeps the page's look;
  a screen reader still gets the emoji. Any other emoji stays in the title, and a message without
  one of the four has a bell.
- **A failed read keeps the messages**, unlike a widget's figures: each says when it was sent, and
  the card names the source that is unavailable.
- **A source whose secret can't be read counts as failed.** Unlike a widget, the card has a place to
  say so.
- **The whole card opens the full list**, whenever there is a message, as a cut text or a link can't
  be reached otherwise. The list draws what the card has, with no request of its own.
- **Hiding is per user and per browser**, in localStorage. A hidden message stays hidden with its
  later updates, until the newest version this browser has seen expires, and as long as the page
  still lists it. When ntfy doesn't say when that is, it is hidden for 30 days: longer than most
  servers keep a message, and the list of keys still doesn't grow without end.
- **An update that raises a hidden message to priority 4 or 5 shows again**, so a "Backup failed" isn't
  lost under a hidden "Backup finished". Once that one is hidden, its later urgent updates stay hidden
  until it expires. A script that sends its failures at the default priority isn't helped.
- **A message's key is a digest of its source's name, its topic's place in the config, its sequence
  and whether it is urgent.** So it survives a restart, and nobody can guess a topic's or a server's
  name from it. The price: after a rename of the source, or a change in the order of its topics, what
  was hidden shows again, and a topic that takes another's place can have a message of the same
  sequence hidden until the old key expires.

Rejected:

- A widget tile: a message is a sentence, not a figure.
- A bell in the top bar: a count to open, where the message itself fits on the page.
- A store of Porch's own: a database, and private messages kept in one more place.
- A long-lived subscription to ntfy: a connection held for a page nobody may be looking at.
- Hiding a message for everyone through ntfy: Porch would need the right to write.
- The palette as the full list: it finds apps, and messages would come up while typing.
- Markdown, and ntfy's emoji for tags: a parser or a table in the page's script, for a line that is
  read at a glance.
- Urgent messages pinned first: an old one would hide what is new.
- A digest of the topic as the message's key: a short topic can be guessed until the digests match,
  also when the hash is slow. A salt would have to be stored, or set by the deployer.
- Every update of a hidden message showing again: a progress message would come back at each step.
- An undo for hiding: a list of hidden messages to show and keep. ntfy still has them.
- Hiding kept per user on the server: again a store of Porch's own.
- Credentials in the address (`?auth=`): addresses end up in logs.

## Traps

- **Later reads ask by time, never by a message's id** (`since=`). Once that message has expired,
  ntfy answers with everything it keeps. They start a little before the newest message, because ntfy
  publishes a scheduled message some seconds after the time it gives it. Reading a message again
  changes nothing.
- **The answer is read line by line**, never whole: ntfy before 2.28 sends all it keeps, however
  much that is.
- **An update, a deletion and a clear are messages of their own** that name the first one's
  `sequence_id`. Without them the card shows what the sender took back.
- **An error or a log line never names the topic**, so it never holds the address of a request.
