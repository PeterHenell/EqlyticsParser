# Eqlytics

Eqlytics reads your EverQuest log while you play and shows live DPS, healing
and damage taken for every fight, and keeps every fight so you can look back
at encounters, spells and trends later. Triggers put timers and warnings over
the game, play a sound or speak when something happens in the log. It runs on your own computer; nothing
is sent anywhere.

## Start

1. In EverQuest, turn on logging once with `/log on`.
2. Unpack the download anywhere you can write and start
   **eqlytics-desktop.exe** (Linux: **eqlytics-desktop**, see below). Eqlytics
   opens in its own window.
3. Open **Settings**, pick your character's log from the list (Eqlytics looks
   in the usual EverQuest `Logs` folders; type the folder if yours is
   elsewhere) and press **Follow log**.

Eqlytics reads the whole log first (a 100 MB log takes about 15 seconds),
then keeps up with new lines as you play. For alerts over the game, open
**Triggers** and click **Add the starter set** (see [Triggers](#triggers)).

Only one copy runs at a time:
starting it again shows the window of the running one.

Closing the window leaves Eqlytics running in the tray, where it keeps
reading the log. Click the tray icon to get the window back. To make the close
button quit instead, untick **Settings > Keep running in the tray when I close
the window**. On a Linux desktop without a tray (GNOME without an extension),
closing the window always quits.

**Windows** needs the Microsoft Edge WebView2 Runtime. Windows 11 has it, and
so do most Windows 10 computers; if the window does not open, install it from
Microsoft.

**Linux** needs GTK 4, WebKitGTK 6.0 and glibc 2.39 or newer:

| | |
|---|---|
| Arch, CachyOS | `sudo pacman -S --needed gtk4 webkitgtk-6.0` |
| Ubuntu 24.04+, Debian 13+ | `sudo apt install libgtk-4-1 libwebkitgtk-6.0-4` |
| Fedora | `sudo dnf install gtk4 webkitgtk6.0` |

Ubuntu lets only listed programs use the sandbox that WebKitGTK needs, so
there Eqlytics closes at once until you list it. Save this as
`/etc/apparmor.d/eqlytics-desktop`, with your own path in the third line:

```
abi <abi/4.0>,
include <tunables/global>
profile eqlytics-desktop /home/me/eqlytics/eqlytics-desktop flags=(unconfined) {
  userns,
}
```

Then run `sudo apparmor_parser -r /etc/apparmor.d/eqlytics-desktop`. Arch,
CachyOS and Fedora do not need this.

Run `./eqlytics-desktop add-to-menu` once to get Eqlytics in your application
menu.

## In the browser instead

The download also holds **eqlytics** (`eqlytics.exe`), the same Eqlytics
without a window of its own. Start it and your browser shows Eqlytics at
http://127.0.0.1:7070; keep its console window open while you use it. Both
programs share settings and data, and only one of them follows the log at a
time. The browser address works while the desktop window runs too.

## Stop

Click **Quit** at the top right, or **Quit** in the tray icon's menu. Eqlytics
saves what it has read and exits. In the browser the page then says it has
stopped; close the tab. Closing the console window of `eqlytics` or pressing
Ctrl-C in it does the same.

On Linux, starting `eqlytics` from a file manager such as Dolphin opens no
terminal, so **Quit** is the way to stop it. If the page is already closed,
open http://127.0.0.1:7070 (or start `eqlytics` again, which just opens the
running copy) and click **Quit**, or run `pkill -x eqlytics` in a terminal.
It does not show in `ps -u` without arguments because that lists only
processes with a terminal; `ps -u "$USER" -f | grep eqlytics` finds it.

Windows may warn that the app is from an unknown publisher (the exe is not
code-signed). Choose **More info**, then **Run anyway**.

## What you see

- **Live**: the current encounter with its timer, raid DPS (and the last 10
  seconds), a chart of DPS for the top eight with the total damage so far on
  its own right-hand axis, damage done, healing with overhealing, damage
  taken, top heals, recent encounters and kills and deaths. Switch between
  this encounter and the whole session. Pets count for their owner. When an
  encounter ends it is saved right away, and "Fight analysis" (or a click on
  it under Recent encounters) opens its breakdown in Analytics.
- **Analytics**: every saved encounter with filters (character, dates,
  enemy, length); an encounter page with timelines, each player's hits,
  misses, hit %, crits and crit % with a fight analysis by skill and by
  damage type (melee, spell by resist type, damage over time, damage shield,
  proc), how their attacks failed (miss, dodge, parry, block, riposte,
  absorb, resisted spell), healing by spell and healing received; trends of one
  player's DPS, HPS or share of raid damage; which log lines Eqlytics does not
  understand yet. Click the title of a section (marked SQL) to open the
  query behind it in the SQL tab.
- **Rename, merge and compare**: on an encounter page, **Rename** gives it
  your own name (handy for test dummy parses). In the encounter list, tick
  encounters to **Merge…** them into one named encounter, or tick two and
  press **Compare** to see every KPI (DPS, damage, hits, misses, hit %,
  crits, crit %, healing, damage taken and more) side by side for the whole
  encounter and for one player, with their DPS over time and skill by skill.
  Renaming and merging never change the parsed data: they save a copy of the
  encounters' rows under the new name, and the originals stay in the list.
  Renaming a copy just changes its name. The enemy filter also finds your
  names.
- **Trim**: on an encounter page, **Trim…** cuts off the start and end, for
  example when damage over time keeps ticking on a training dummy after you
  stopped attacking. Drag the two handles on the chart (or use the arrow
  keys, or type the times); the end starts out at the last attack when only
  damage over time follows it. The duration, damage and DPS of the part you
  keep are shown as you go. The name starts as "Trimmed" plus the encounter's
  name and can be changed before saving. The trimmed encounter is saved as a
  new copy; the original stays as it is.
- **Loot**: every item you looted and the money you got. Type part of a name
  in the search to see if and when an item was looted. **Looted items** has one line per
  item with how often it was looted, first and last time, and what it sold
  for (click a header to sort, click an item to see each time it was looted);
  **Recently looted** lists each one, newest first, with where it went
  (inventory, bank, sold or destroyed, on servers that log that). Below are
  the money per day, the biggest money drops and the latest money. Every
  section title opens its query in the SQL tab.
- **Search**: find any line in your log, newest first. A line matches when it
  has all the words you type, in any order; put a phrase in quotes to match it
  exactly, such as `"tells you"`. Dates and times are written as in the log, so
  `opal "Aug 15"` finds opals on that day. Click a line to see what happened
  around it. Archived logs are searched too, and nothing has to be imported
  first: a 500 MB log takes about half a second or less once your computer has
  it in memory (the first search can take longer on a slow disk).
- **SQL**: run your own queries over the saved fights and see the results.
  Only a single read-only SELECT is allowed, and it can read nothing outside
  the data folder, so a query cannot change or damage your data.
- **Settings**: log file, data folder, fight gap (seconds without damage
  before a fight ends, 15 by default), guild roster file, and whether to
  follow the log as soon as Eqlytics starts.

**Replay** in Settings plays an old log back as if it were happening now, at
up to 100 times speed, without saving anything: handy to try Eqlytics out.

## Custom servers

Some custom (emulator) servers write the log differently from the official
servers. Settings has a **Log format (parser)** choice for that:

- **Auto** (the default) picks by the server in the log file name
  (`eqlog_Char_ratquest.txt` gets the Ratquest parser), else EverQuest live.
- **EverQuest live**: the official Daybreak servers.
- **Ratquest emu parser**: the Ratquest custom EQEmu server. It also reads
  enemy spells landing on you ("Lava sears your skin.  You have taken N points
  of damage."), damage shields ("X was hit by non-melee for N points of
  damage."), the spell name in brackets after spell damage, and heals in the
  "X has healed Y for N points of damage." form. Heals the server logs with
  no caster ("You have been healed for N points of damage.") count as your
  own: the ones right after your melee hit show as **Melee lifetap**, the
  rest as **Unnamed heal**. "You perform an exceptional heal! (N)" marks the
  heal after it as a crit, with N as the full heal (the rest is overheal).
  "Flow scores a critical hit! (N)" and "Flow lands a Crippling Blow!(N)"
  mark the melee hit before them as a crit, and "You deliver a critical
  blast! (N) (Spell)" marks your next damage with that spell. The server's
  `[NMS]` lines give the loot: items added to inventory or bank, sold from
  the loot window or destroyed, and money from corpses.

A change applies to lines read from then on. To read fights you already
imported again, use **Reparse the whole log** (below).

## Keep the log small

EverQuest only ever adds to its log, and a log of hundreds of megabytes can
slow the game down. **Settings > Keep the log small** archives it: the log
moves to an `archive` folder next to it, and the game starts a new one with
its next line. **Archive now** does it once; tick **Archive by itself** to do
it whenever the log reaches the size you set (100 MB unless you change it).
That happens only while Eqlytics follows the log, and never during a fight.

- The log is moved, not copied and emptied, so what the game writes ends up in
  the archive or in the new log, and Eqlytics reads both. One gap remains on
  Windows: it refuses the game its log during the move itself, well under a
  millisecond, and the game may drop a line it writes right then. Eqlytics
  therefore waits up to ten seconds for a second without new lines.
- Saved fights stay as they are, and the live view carries on.
- The archive is compressed once no program writes to it any more, to about a
  tenth of its size. Eqlytics deletes the uncompressed file only after
  reading the compressed one back and comparing it. It is a normal
  Zstandard file (`.txt.zst`), which 7-Zip and the `zstd` tool can open.
- If a program that has the log open keeps Windows from moving it, nothing
  changes and Eqlytics says so. Close that program, or
  try again after leaving the game.

Archives are yours to move or delete. An archive in the folder is read again
by **Reparse the whole log**; fights from one you deleted stay as they are.
`eqlytics parse` and `coverage` and **Replay** also read `.txt.zst` files.

## Reparse the whole log

After an update that parses more lines, or parses them better, the fights you
already stored keep the old results. **Settings > Reparse the whole log**
fixes that for the selected log: after you confirm, it deletes everything
stored from that log and its archives (other logs' data stays), reads them again from the
first line with the current parser, and keeps following it. Encounters you
renamed, merged or trimmed from that log are deleted too: rename, merge and
trim them again on the fresh data. Whatever was
running (following or a replay) is stopped first. The header shows
**Reparsing** until it has caught up.

The command line equivalent is `eqlytics parse -out <data folder> -fresh
<log>` (run it while Eqlytics is not following that log). It reads only the
file you name, so run it for each archive too.

## Coming from the old Eqlytics app

Run `eqlytics import-settings path\to\settings.json` to take over the log
file and fight gap from its `settings.json`.

## Triggers

A trigger watches the log for a text you choose and answers with a countdown
timer or a large text (a splash) over the game, a sound or speech, while
Eqlytics follows the log. The **Triggers** page has them in folders.

**Start with the starter set.** **Add the starter set** gives you ready-made
triggers, switched on for the character you play: enrage (with a timer),
rampage, Death Touch, being summoned or stunned, spells that are interrupted,
fizzle or are resisted, a broken mesmerize, invisibility or levitation that is
about to end, a failed feign death, tells, invitations and more. Two start
switched off: a mesmerize timer, which needs the time of your own spell, and
one for every spell that wears off a target. They are ordinary triggers: change
them, switch off what you do not need, or delete the folder. To get the button
back, delete the folder and open **Triggers** again.

**Make one** with **New trigger**, or find a line on the **Search** tab, click
it and choose **Create trigger from this line**.

- *When a line of the log has* is plain text, or a regular expression. Upper
  and lower case are the same unless you tick **Match case**. `{C}` stands for
  your character's name. In an expression `{S}` stands for any text and `{N}`
  for a number, as in GINA, and texts can use what a part found: with
  `^(?<mob>.+) has been mesmerized` the text `${mob}` becomes the name.
- *Then* is what happens: a text, a sound, something to say.
- *Timer* starts a bar that counts down, again and again if you like, or up.
  Times are seconds or `1:30`. It can warn before the end, do something at the
  end, and stop early when another line comes (the mez broke). A line that
  captures the same name stops only the bar of that one.
- *Try it* shows whether a line matches, shows and plays the result, and
  **Test on my log** finds every line in your log and its archives that would
  have fired.

**Switches.** All your characters share the triggers, but each has its own
switches. Pick the character at the top; Eqlytics uses the switches of the one
whose log it follows. A trigger runs when it and all folders above it are on,
so one click turns a whole folder off without changing what is inside. A
trigger you make is on for the character picked, and off for the others.
**Copy from** gives a character the switches of another one.

**Folders.** Drag triggers and folders to where you want them, or pick the
folder in the editor. Rest on a closed folder while dragging to open it.

**Share.** **Export** saves the open folder or trigger, or everything, as an
`.eqtriggers` file in your Downloads folder, with its sound files. **Import**
takes such files and GINA packages (`.gtp`). An imported folder starts switched
off. Importing a newer version updates the triggers where they are and keeps
your switches. GINA's clipboard texts and counters are not supported, and its
packages do not hold their sound files; the page lists what it left out.

Everything is in files next to the settings file: `triggers.json`,
`characters.json` for the switches, and the `sounds` folder. You can edit or
copy them while Eqlytics runs. The same from the command line:

```
eqlytics triggers import "Respawn Timer.gtp"       a GINA file, or a .eqtriggers pack
eqlytics triggers list
eqlytics triggers on -character Anamorf_aradune "Respawn Timer"
eqlytics triggers test -on path/to/eqlog_Anamorf_aradune.txt
eqlytics triggers watch path/to/eqlog_Anamorf_aradune.txt
eqlytics triggers export "Respawn Timer" respawn.eqtriggers
```

### Overlays

Timers and splashes lie over the game and let every click through. **Settings >
Trigger overlays** shows your monitors with an area for each of the two: drag
an area to move it, or its corner to change its size, and pick another monitor
from the list. **Show examples** shows where they end up. Positions are kept as
a share of the monitor, so they stay in place when the resolution changes, and
the text grows with the resolution. Run the game in a window or a borderless
window: an exclusive full screen hides everything else.

Replay an old raid (**Settings > Replay**) to see and hear your triggers
without playing.

### Sound and speech

A trigger can play one of six built-in sounds (chime, bell, alarm, horn, tick,
success) or your own WAV, MP3 or Ogg file (the first minute of it): choose
**Add a file** in the list of sounds. **Settings > Trigger sound and speech**
has the volume and a mute switch; the desktop app also has **Mute triggers** in
its tray menu.

On Windows, triggers speak with the voices of Windows. On Linux they use your
desktop's speech service (`spd-say`) if it has a voice. Many systems, such as
Arch and CachyOS, come without one; then triggers stay silent until you click
**Download the voice** (there, or in the trigger editor), which gets the
program Piper and an English voice from GitHub (89 MB, kept in
`~/.local/share/eqlytics-voice`; delete that folder to remove it). Nothing you
hear is sent anywhere. Linux sound goes through PipeWire or PulseAudio.

These choices are yours and not part of shared triggers. They are kept in
`overlays.json` next to the settings file.

## Several characters

Eqlytics follows one log at a time. When you go on with another character,
whose log lies in the same folder, it switches to that log once the old one
has been quiet for 10 seconds. To stay on one log, untick **Settings > Switch
to the character I am playing**.

## Updates

While it runs, Eqlytics asks GitHub once an hour whether a newer release is
out. When there is one, an **Update to vX.Y.Z** button shows at the top of the
page; **Settings > Updates** has the same button, a **Check for updates**
button to ask right away, and a link to what changed.

Right after a release is published, its downloads take a few minutes to
appear. Until then Eqlytics shows the new version without an install button
and says why, and it checks again every two minutes.

Installing downloads the release for your system, checks it against the
release's `SHA256SUMS.txt`, makes sure the new program starts, and puts it in
place of the old one (kept as `.old` until the next start). When `eqlytics` and
`eqlytics-desktop` lie in the same folder, both are replaced. Eqlytics then
saves what it has read and restarts by itself. The folder that holds the
programs must be one you can write to.

Versions before 2.0 only update `eqlytics` itself. To get the desktop window,
download 2.0 or later by hand once and unpack it over the old folder. Your
settings and saved fights lie elsewhere and stay as they are.

Versions before 1.2 cannot update themselves: download that release by hand
once.

## Let an AI agent analyse your fights

Eqlytics is also an MCP server, so an AI agent such as Claude can look
through your saved fights itself and answer questions like "why was my DPS
lower on the Sandman last night than the week before?". The agent can only
read: it lists characters and encounters, opens an encounter's breakdown,
follows a player's trend, checks which log lines were not understood, and
runs its own read-only SQL. It cannot change or delete anything, and nothing
outside the data folder can be read.

There are two ways to connect it:

- **While Eqlytics is running**, point the agent at
  `http://127.0.0.1:7070/mcp`. This one also shows the fight going on right
  now (`live_snapshot`). In Claude Code:

  ```
  claude mcp add --transport http eqlytics http://127.0.0.1:7070/mcp
  ```

- **Without the app running**, let the agent start Eqlytics itself with the
  `mcp` command. It reads the data folder from your settings (or `-data
  DIR`). In Claude Code:

  ```
  claude mcp add eqlytics -- C:\path\to\eqlytics.exe mcp
  ```

  For Claude Desktop, add this to its `claude_desktop_config.json`
  (Settings, Developer, Edit Config) and restart it:

  ```json
  {
    "mcpServers": {
      "eqlytics": { "command": "C:\\path\\to\\eqlytics.exe", "args": ["mcp"] }
    }
  }
  ```

Then ask in plain words, for example "Compare Anamorf's last three
encounters against Xaendar" or "Which of my spells crit most often this
week?".

## When something does not work

- **No overlay over the game.** Run EverQuest in a window or a borderless
  window, not in exclusive full screen. Click **Show examples** in **Settings >
  Trigger overlays**: if they show, the overlays work and the trigger did not
  fire.
- **A trigger does not fire.** It and the folders above it must be on for the
  character you play, `/log on` must be set in the game, and the header must
  say **Live**. Open the trigger and click **Test on my log** to see if its
  text matches any line at all.
- **No sound.** Look at the volume and **Mute** in **Settings > Trigger sound
  and speech**; **Play** there tries a sound and shows an error if there is
  one.
- **No speech on Linux.** Click **Download the voice** in the same place.
- **The window does not open.** See [Start](#start) for what Windows and Linux
  need. The browser version, `eqlytics`, needs none of it and shows overlays
  too.

## Where things are kept

- Settings: `%AppData%\eqlytics\config.json`, and next to it your triggers
  (`triggers.json`, `characters.json`, `sounds`) and overlays (`overlays.json`)
- Saved fights: `%LocalAppData%\eqlytics\data` (change it in Settings; empty
  means do not save). These are Parquet files that open in DuckDB, Python or
  Excel's Power Query.

On Linux the same files are under `~/.config/eqlytics` and
`~/.local/share/eqlytics`.

## Command line

`eqlytics -h` and `eqlytics <command> -h` list everything. Useful ones:

```
eqlytics serve -log C:\...\eqlog_Char_server.txt     follow this log right away
eqlytics serve -replay eqlog_Char_server.txt -speed 10
eqlytics parse -out data eqlog_Char_server.txt       import a log without the UI
eqlytics parse -parser ratquest-emu -out data eqlog_Char_server.txt
eqlytics coverage -parser ratquest-emu eqlog_Char_server.txt   lines the parser does not know
eqlytics query -data data "SELECT * FROM encounters ORDER BY damage_dealt DESC LIMIT 10"
eqlytics mcp                                         MCP server on stdin/stdout for AI agents
eqlytics version
```
