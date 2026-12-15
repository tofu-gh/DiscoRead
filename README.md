# DiscoRead: your KOReader book as your Discord status

Shows the book you're reading in KOReader, its author, cover and your progress as your Discord status:

<p align="center">
  <img src="docs/status-card.png" alt="Discord profile card: Playing Reading, Xenos by Dan Abnett, 44.2%, with the book's cover and a reading timer" width="275">
</p>

Your name in Discord's member list and user panel shows the app name too:

<p align="center">
  <img src="docs/status-bar.png" alt="Discord user panel showing Reading under the user's name" width="354">
</p>

It works on every device KOReader runs on: Kobo, Kindle, PocketBook, BOOX and other Android readers, and Linux.

## Why there are two parts

Discord only accepts a status from the Discord app running on the same computer. There is no web API for it. E-readers can't run Discord, so DiscoRead has two parts:

- **The KOReader plugin** (`discoread.koplugin`) on your e-reader. It reports what you're reading.
- **The DiscoRead helper**, one small file on a computer where Discord is open. It finds the cover and passes everything on to Discord.

Both need to be on the same Wi‑Fi network. Your status shows only while Discord is open on that computer.

## Setup (about two minutes)

### 1. On your computer

Download the helper for your system and open it. Nothing else needs installing.

| System | File |
|---|---|
| Windows | `discoread-windows-x64.exe` (`-arm64` for ARM PCs) |
| Mac with Apple silicon | `discoread-macos-arm64` |
| Intel Mac | `discoread-macos-x64` |
| Linux | `discoread-linux-x64` / `-arm64` |

A window opens with a **4-digit pairing code**. Keep the window open while you read.

- **Mac:** the first time, right-click the file, choose **Open**, then confirm, because the file comes from the internet. If macOS opens it in TextEdit or refuses, run `chmod +x` on the file in Terminal first.
- **Windows:** if SmartScreen warns you, choose **More info ▸ Run anyway**. When Windows asks about network access, allow **Private networks** so your e-reader can find the computer.

### 2. On your e-reader

1. Copy the `discoread.koplugin` folder into KOReader's `plugins` folder:
   - **Kobo:** `.adds/koreader/plugins/`
   - **Kindle:** `koreader/plugins/`
   - **PocketBook:** `applications/koreader/plugins/`
   - **Android and BOOX:** `koreader/plugins/` on internal storage
2. Restart KOReader.
3. Open a book, then go to **Tools ▸ Discord status ▸ Connect to computer…**
4. Type the 4-digit code from the helper window.

That's it. Your status updates as you read, clears when you close the book or the device sleeps, and clears itself after 10 minutes without reading.

**If your computer isn't found automatically** (common on Kindle, whose firewall blocks the reply), type the address the helper window shows, such as `192.168.1.20`.

## Settings

Everything is under **Tools ▸ Discord status**:

- **Show reading on Discord:** pause or resume your status.
- **Hide book title and author:** shows only "Reading a book" and your progress.
- **Disconnect:** unpairs this e-reader.

To unpair every e-reader from the computer, run the helper once with `-forget-devices`.

## Privacy and battery

- The plugin sends the title, authors, ISBN and progress only to the helper on your own network. It never contacts Discord or any other server itself.
- The helper looks up covers on Open Library and Apple Books. Covers are shown through the wsrv.nl image proxy, which pads them to Discord's square frame.
- The plugin never turns on Wi‑Fi by itself. It sends at most one update every 30 seconds while you turn pages, and backs off for 2 minutes if the computer isn't reachable.
- Pairing tokens are stored as hashes in the helper's settings file:
  - Windows: `%AppData%\DiscoRead\config.json`
  - macOS: `~/Library/Application Support/DiscoRead/config.json`
  - Linux: `~/.config/DiscoRead/config.json`

## For maintainers: building a release

Users never create a Discord application. The maintainer creates one, once, and its ID is built into every release download. The ID isn't secret: it only tells Discord which name and image to show.

The status title comes from the application's name. Discord adds its own "Playing" in front, because it has no "Reading" activity type. With the application named `Reading`, statuses read "Playing **Reading**".

1. Create the application at <https://discord.com/developers/applications> and name it `Reading`.
2. Under **Rich Presence ▸ Art Assets**, upload an image with the key `koreader`. It's shown when no cover is found, or when the title is hidden.
3. Build all six helpers with the application ID baked in:

```sh
./build.sh <application id>
```

A build without an ID asks for one on first run (`-client-id`), then remembers it.

Tests:

```sh
cd companion && go test -race ./...    # helper, with a fake Discord
python3 tests/e2e.py <helper binary>   # plugin under LuaJIT, real helper, fake Discord
```

Ports: the helper uses TCP 7732 for status updates and UDP 7733 for discovery.
