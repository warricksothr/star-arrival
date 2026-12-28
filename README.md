# StarArrival

Cinematic location titles for Star Citizen, in the style of classic sci-fi films. When you arrive somewhere, its name types itself out in the lower left of the screen, followed by everything around it:

```
New Babbage
microTech, Stanton System
```

It covers any named place the game reports: systems, planets, moons, stations, cities and facilities. Places hidden from the star map are not shown.

StarArrival is a modified version of [Star Big Title](https://github.com/GrakePch/star-big-title) by GrakePCH. It reads the game's official Telemetry API and never opens the game process.

## Run it (Windows)

You need [Node.js](https://nodejs.org) 22 or later.

```
npm install
npm start
```

Then connect it to the game:

1. In Star Citizen, open **Options → Comms, FOIP, VR & Head Tracking**. Set **Local Services Access** to **Local Only** and **Game Telemetry** to **Yes**.
2. Click **Game Telemetry Passphrase** to copy it. Paste it into StarArrival and click **Connect**.

Play in windowed or borderless mode, with the game in the foreground. Closing the settings window leaves the app running in the system tray.

Press **Ctrl + Alt + F8** to replay the title for where you are now.

## Settings

- **Title size** runs from 50% to 150%.
- **Same-location cooldown** stops a place from announcing itself again too soon (60 seconds by default).
- **Typing sound** can be previewed, adjusted or turned off.
- **Recording Capture Test** keeps a sample title on screen while you set up OBS. Capture the window named **StarArrival - Overlay**.

The typing speed and pauses are the constants at the top of `src/overlay.js`. How long a finished title stays up is `HOLD_MS` in `src/overlay.cjs`.

## Develop

- `npm test` runs the unit tests.
- `npm run check:release` runs the whole app against a fake game.
- `npm run dist` builds a portable Windows EXE and a ZIP in `dist/`.

## Privacy and licensing

Telemetry stays on your PC and no flight history is saved. Your passphrase is encrypted locally so the app can reconnect. **Forget passphrase** removes it.

The code is under the [MIT license](LICENSE). Chinese location names come from [TheWanderingCitizen/SCCL](https://github.com/TheWanderingCitizen/SCCL) under [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/). The Star Citizen SDK files have their own [license](sdk/LICENSE), which requires tools like this to stay free and non-commercial. See [third-party notices](THIRD_PARTY_NOTICES.txt).

Independent community project. Neither RSI nor Cloud Imperium Games endorses or supports it.
