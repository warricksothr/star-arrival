# StarArrival

Cinematic location titles for Star Citizen, in the style of classic sci-fi
films. When you arrive somewhere, its name types itself out in the lower left
of the screen, followed by everything around it. After quantum travel it
appears as you drop out, however far away that is:

```
New Babbage
microTech, Stanton System
```

<p align="center">
  <img src="docs/levski.webp" width="800" alt="A ship drops out of quantum travel in front of an asteroid cluster. In the lower left of the cockpit view, &quot;Levski&quot; types itself out, then &quot;Nyx System&quot; beneath it, and both fade away.">
</p>

It covers any named place the game reports: systems, planets, moons,
stations, cities and facilities. Places hidden from the star map are not
shown.

This is an independent community project. Neither RSI nor Cloud Imperium
Games endorses or supports it.

## Using it

StarArrival is one Windows program with nothing to install. Download
`star-arrival.exe` from
[Releases](https://github.com/warricksothr/star-arrival/releases) and run it.
It lives in the system tray. It is not signed, so Windows may ask before
running it the first time; `SHA256SUMS` beside it is there to check it against.

1. In Star Citizen, open Options > Comms, FOIP, VR & Head Tracking. Set
   Local Services Access to Local Only and Game Telemetry to Yes.
2. Click Game Telemetry Passphrase to copy it.
3. Click the StarArrival icon in the tray and choose "Connect with the
   passphrase I copied".

Play in windowed or borderless mode. Press Ctrl+Alt+F8 in the game to show
where you are now.

The tray menu also plays a sample title, and sets the title's size and height
and the typing sound. The normal height fits between the chat and the status
icons. The time before the same place shows again is
`cooldown_seconds` in `%AppData%\StarArrival\settings.json`.

### Pictures

"Save a picture of each title" saves what is on the screen over the game's
window, title included, once the title is fully typed. With it on,
Ctrl+Alt+F8 is a quick way to take one. The menu says how the last one went,
and `log.txt` beside the pictures has the rest. The pictures stay on this computer, in
`%LocalAppData%\StarArrival\pictures`, and show whatever the game showed,
chat and names included.

### Recording

OBS's Game Capture sees only the game, so titles need a source of their own:

1. In the tray menu, turn on "Ready for recording (OBS)". The overlay then
   stays over the game between titles, fully transparent, where OBS can find
   it. It is off by default because a window kept over the game can cost a
   little performance.
2. In OBS, add a Window Capture source above the game. Choose
   `[star-arrival.exe]: StarArrival - Overlay`, set the capture method to
   Windows 10 (1903 and up), and turn off Capture Cursor. Place it exactly
   where the game source is.

Hide that source in OBS to leave titles out of the recording while still
seeing them yourself. Display Capture records everything on the screen, so it
always includes them.

Titles use the names the game shows. The font covers Latin, Greek and
Cyrillic, so names in Chinese, Japanese or Korean do not appear correctly.

## What it does with your data

- It reads telemetry from the game on this computer and sends nothing
  anywhere. It keeps no record of where you went, unless you turn on
  pictures.
- The passphrase is encrypted by Windows for your account, in
  `%AppData%\StarArrival`. "Forget the passphrase" deletes it.
- It never opens the game's process or files. The title is a separate window
  on top of the game's.
- While connected, it checks about 30 times a second whether Ctrl, Alt and F8
  are held. It reads no other keys.

Report a problem, including a privacy one, at
[github.com/warricksothr/star-arrival](https://github.com/warricksothr/star-arrival).

## Development

| Package | Purpose |
|---|---|
| `internal/title` | What a title says, and its pacing. The timings are constants at the top. |
| `internal/render` | Draws a title into pixels. |
| `internal/sound` | Synthesizes the typing. |
| `internal/app` | Decides when a title shows. |
| `internal/win` | The only package that talks to Windows. |

Telemetry and arrival detection come from
[sctel](https://github.com/warricksothr/sctel).

```sh
just ci      # vet, gofmt, tests, the Windows build
just sample  # draw a title into bin/, on any system
just build   # bin/star-arrival.exe, from any system
just run     # from WSL: build it, close the running copy, start the new one
just tag v0.1.1-test1  # publish a build
just notices # rebuild THIRD_PARTY_NOTICES.txt after changing a dependency
```

`just run` keeps its copy in `%LocalAppData%\StarArrival`. `just tag` pushes a
tag, and GitHub then tests that commit, builds the program and publishes it
with its checksum under
[Releases](https://github.com/warricksothr/star-arrival/releases). A version
with a dash in it is marked as a pre-release. Nothing is built on GitHub
without a tag. The tray menu shows which version is running.

To try it without the game, play a recording with `sctel replay`. Set
`SCTEL_PASSPHRASE` to the same thing for both programs. Titles show only over
a window that looks like the game's, so the sample in the tray menu is the
quicker way to see one.

Every build is cgo-free (`CGO_ENABLED=0`).

## License

MIT. See [LICENSE](LICENSE), and
[THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) for what the program is built
with. StarArrival began as a fork of
[Star Big Title](https://github.com/GrakePch/star-big-title) by GrakePCH, and
its arrival rules live on in sctel.

The [Jura](https://github.com/ossobuffo/jura) font is under the
[SIL Open Font License](internal/render/fonts/OFL.txt). The Star Citizen SDK
schema in sctel is under the Star Citizen Developer Terms and Licence, which
requires tools like this one to stay free and non-commercial.
