# DiscoRead: your KOReader book as your Discord status

> **Beta.** DiscoRead works, but it hasn't been tested on many devices yet. Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on yours.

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

Both need to be on the same Wi‑Fi network, unless you add the [optional Tailscale setup](#optional-reading-away-from-home-with-tailscale). Your status shows only while Discord is open on that computer.

## Setup (about two minutes)

Everything is on the [releases page](https://github.com/tofu-gh/DiscoRead/releases). DiscoRead is in beta, so the newest version is marked **Pre-release**.

### 1. Install the plugin on your e-reader

1. Download `discoread.koplugin.zip`, unzip it, and copy the `discoread.koplugin` folder into KOReader's `plugins` folder:
   - **Kobo:** `.adds/koreader/plugins/`
   - **Kindle:** `koreader/plugins/`
   - **PocketBook:** `applications/koreader/plugins/`
   - **Android and BOOX:** `koreader/plugins/` on internal storage

   Copy the folder itself, so you end up with `plugins/discoread.koplugin/main.lua`. A zip left in `plugins` is ignored. Kobo, Kindle and PocketBook show up as a drive when plugged in by USB. For Android or BOOX with a Mac, see [Copying to an Android or BOOX device from a Mac](#copying-to-an-android-or-boox-device-from-a-mac).
2. Restart KOReader. On Android, use **Exit** in KOReader's menu, then open it again.
3. Check that **Discord status** now appears in the **Tools** menu (the wrench).

#### Copying to an Android or BOOX device from a Mac

Android devices don't show up in Finder. Use one of these:

- **Over USB:** install [OpenMTP](https://openmtp.ganeshrvel.com) (free). Plug in the device and, when it asks what the USB connection is for, choose **File transfer**. Open `koreader/plugins/` in OpenMTP and drag in the unzipped `discoread.koplugin` folder.
- **Over Wi‑Fi, on BOOX:** open **BooxDrop** on the BOOX, open the address it shows in your Mac's browser, and upload `discoread.koplugin.zip`. Then, in the BOOX file manager, unzip it and move the `discoread.koplugin` folder into `koreader/plugins/`.

On Windows and Linux, the device usually appears in the file manager once you choose **File transfer** on it.

### 2. Start the helper on your computer

Download the helper for your system. Nothing else needs installing.

| System | File |
|---|---|
| Mac with Apple silicon (M1 or later) | `discoread-macos-arm64.zip` |
| Intel Mac | `discoread-macos-x64.zip` |
| Windows | `discoread-windows-x64.exe` (`discoread-windows-arm64.exe` for ARM PCs) |
| Linux | `discoread-linux-x64.zip` (`discoread-linux-arm64.zip` for ARM) |

When the helper opens, a window shows a **4-digit pairing code** and your computer's address. Keep that window open while you read. Closing it stops your status.

#### Mac

The helper isn't from the App Store, so macOS asks you to approve it once.

1. Open the downloaded zip to get the `discoread` file. Safari usually unzips it for you. Move it wherever you'd like to keep it, such as your Applications folder.
2. Double-click `discoread`. macOS says it can't verify the file. Click **Done**.
3. Open **System Settings ▸ Privacy & Security** and scroll down to **Security**. Next to the message about `discoread`, click **Open Anyway**, enter your password, then click **Open Anyway** again. The button only appears for about an hour after step 2.
4. A Terminal window opens with your pairing code.
5. If macOS asks whether `discoread` may accept incoming network connections, click **Allow**. Without this, your e-reader can't reach it.

On macOS 14 Sonoma or earlier, you can skip step 3: right-click `discoread`, choose **Open**, then click **Open**.

To start the helper automatically, add `discoread` under **System Settings ▸ General ▸ Login Items ▸ Open at Login**.

If you prefer Terminal, this approves and starts it in one go:

```sh
xattr -d com.apple.quarantine ~/Downloads/discoread && ~/Downloads/discoread
```

#### Windows

Double-click the `.exe`. If SmartScreen warns you, choose **More info ▸ Run anyway**. When Windows asks about network access, allow **Private networks** so your e-reader can find the computer.

#### Linux

Unzip the file and run `./discoread` in a terminal.

### 3. Pair them

1. On the e-reader, open a book, then go to **Tools ▸ Discord status ▸ Connect to computer…**
2. Type the 4-digit code from the helper window.

**If your computer isn't found automatically** (common on Kindle, whose firewall blocks the reply), type the address the helper window shows, such as `192.168.1.20`.

That's it. Your status updates as you read, clears when you close the book or the device sleeps, and clears itself after 10 minutes without reading.

## Optional: reading away from home with Tailscale

By default, your status updates only while the e-reader is on the same Wi‑Fi as the computer. With [Tailscale](https://tailscale.com), it also updates when you read elsewhere. The computer still needs to be on, with Discord open.

You always **connect the first time at home**: pairing is refused over the internet. After that, the plugin tries your home address first and switches to the away-from-home address automatically when home isn't reachable.

### Option A: Tailscale on the e-reader (Android and BOOX)

Nothing is exposed to the internet.

1. Install Tailscale on the computer and on the e-reader, signed in to the same account.
2. In KOReader, go to **Tools ▸ Discord status ▸ Away-from-home address…** and enter the computer's Tailscale address with the port, such as `my-mac:7732` or `100.101.102.103:7732`. The Tailscale app lists the address.

Kobo, Kindle and PocketBook have no official Tailscale app, so use option B for those.

### Option B: Tailscale Funnel (any e-reader, including Kobo and Kindle)

Funnel gives the helper a public HTTPS address, so the e-reader needs no Tailscale at all.

1. Install Tailscale on the computer. On a Mac, Funnel needs the open-source version of Tailscale (`brew install tailscale`), not the App Store app.
2. Run this on the computer:

   ```sh
   tailscale funnel --bg 7732
   ```

   The first time, Tailscale walks you through turning on HTTPS and Funnel for your account. It then shows your address, such as `https://my-mac.tail1234.ts.net`.
3. Give that address to your e-readers, either way:
   - **Before pairing:** start the helper once with `-remote https://my-mac.tail1234.ts.net`. It remembers the address and hands it to every e-reader you connect afterwards.
   - **After pairing:** enter it under **Tools ▸ Discord status ▸ Away-from-home address…**

Through Funnel, the helper only accepts status updates from e-readers you have already paired. It refuses pairing and doesn't reveal the computer's name. To turn Funnel off:

```sh
tailscale funnel --https=443 off
```

## Settings

Everything is under **Tools ▸ Discord status**:

- **Show reading on Discord:** pause or resume your status.
- **Hide book title and author:** shows only "Reading a book" and your progress.
- **Away-from-home address:** the optional Tailscale address, described above.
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
3. To publish a release, add the application ID as a repository variable named `DISCORD_CLIENT_ID` (**Settings ▸ Secrets and variables ▸ Actions ▸ Variables**). Then raise `Version` in `companion/server.go` and run the **Release** workflow from the **Actions** tab. It tests, builds every download, and publishes the release.

To build locally instead, pass the application ID to `build.sh`:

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

Helper options:

| Option | What it does |
|---|---|
| `-remote <address>` | Away-from-home address handed to e-readers when they pair. `-remote none` removes it. |
| `-forget-devices` | Unpairs every e-reader, then exits. |
| `-allow-local-pairing` | Allows pairing from the same computer, for KOReader on Linux or macOS. Don't combine it with Funnel. |
| `-port <n>` | Uses a different port than 7732. |
| `-client-id <id>` | Sets the Discord application ID, for builds without one. |
