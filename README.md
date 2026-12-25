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

Both need to be on the same Wi‑Fi network, unless you add the [optional Tailscale setup](#step-4-optional-reading-away-from-home). Your status shows only while Discord is open on that computer.

## Setup (about two minutes)

Everything is on the [releases page](https://github.com/tofu-gh/DiscoRead/releases). DiscoRead is in beta, so the newest version is marked **Pre-release**. On the computer, one line in Terminal or PowerShell installs the helper.

Follow the steps in order. Where a step asks a question, your answer says which part to read next.

1. [Install the plugin on your e-reader](#step-1-install-the-plugin-on-your-e-reader)
2. [Start the helper on your computer](#step-2-start-the-helper-on-your-computer)
3. [Pair them](#step-3-pair-them)
4. [Optional: reading away from home](#step-4-optional-reading-away-from-home)
5. [Optional: running in the background](#step-5-optional-running-in-the-background)

### Step 1: Install the plugin on your e-reader

Download `discoread.koplugin.zip` and unzip it. You'll copy the `discoread.koplugin` folder itself into KOReader's `plugins` folder, so you end up with `plugins/discoread.koplugin/main.lua`. A zip left in `plugins` is ignored.

**Which e-reader do you have?**

- **Kobo, Kindle or PocketBook:** go to [1a](#1a-kobo-kindle-or-pocketbook).
- **Android or BOOX, with a Mac:** go to [1b](#1b-android-or-boox-with-a-mac).
- **Android or BOOX, with Windows or Linux:** go to [1c](#1c-android-or-boox-with-windows-or-linux).

#### 1a. Kobo, Kindle or PocketBook

1. Plug the e-reader into your computer by USB. It shows up as a drive.
2. Copy the `discoread.koplugin` folder into:
   - **Kobo:** `.adds/koreader/plugins/` (`.adds` is hidden: on a Mac, press Cmd+Shift+. in Finder to show it)
   - **Kindle:** `koreader/plugins/`
   - **PocketBook:** `applications/koreader/plugins/`
3. Eject the e-reader, then go to [Finish step 1](#finish-step-1).

#### 1b. Android or BOOX, with a Mac

Android devices don't show up in Finder. **Do you want to use a cable or Wi‑Fi?**

- **Cable:** install [OpenMTP](https://openmtp.ganeshrvel.com) (free). Plug in the device and, when it asks what the USB connection is for, choose **File transfer**. In OpenMTP, open `koreader/plugins/` on internal storage and drag in the `discoread.koplugin` folder.
- **Wi‑Fi (BOOX only):** open **BooxDrop** on the BOOX, open the address it shows in your Mac's browser, and upload `discoread.koplugin.zip`. Then, in the BOOX file manager, unzip it and move the `discoread.koplugin` folder into `koreader/plugins/`. If unzipping creates a second `discoread.koplugin` folder inside the first, move the inner one into `plugins` instead.

Then go to [Finish step 1](#finish-step-1).

#### 1c. Android or BOOX, with Windows or Linux

1. Plug in the device. When it asks what the USB connection is for, choose **File transfer**. It appears in your file manager.
2. Copy the `discoread.koplugin` folder into `koreader/plugins/` on internal storage.
3. Go to [Finish step 1](#finish-step-1).

#### Finish step 1

1. Restart KOReader. On Android, use **Exit** in KOReader's menu, then open it again. Switching away from the app isn't enough.
2. Open the **Tools** menu (the wrench).

**Is Discord status in the list?**

- **Yes:** go to [Step 2](#step-2-start-the-helper-on-your-computer).
- **No:** the folder is in the wrong place. Check that `plugins/discoread.koplugin/main.lua` exists, with no extra folder in between, then restart KOReader again.

### Step 2: Start the helper on your computer

**Which computer has Discord on it?**

- **Mac or Linux:** open **Terminal** (on a Mac, it's in Applications ▸ Utilities), paste this line and press Return:

  ```sh
  curl -fsSL https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.sh | sh
  ```

- **Windows:** open **PowerShell** (search for it in the Start menu), paste this line and press Enter:

  ```powershell
  irm https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.ps1 | iex
  ```

That one line downloads the newest helper, checks it against the release's checksums, and sets it to run in the background and start by itself when you log in. There's no window to keep open, and no security warning to click through. It updates itself after that, and running the line again is always safe: it updates DiscoRead and keeps your pairings. You can [read the script](install.sh) first ([Windows](install.ps1)).

**If your computer asks about network access**, allow it, so your e-reader can find the computer: on a Mac, click **Allow** if asked whether `discoread` may accept incoming connections; on Windows, allow **Private networks**.

Go to [Finish step 2](#finish-step-2).

<details>
<summary><b>Prefer to download the file yourself?</b></summary>

Download the helper for your system from the [releases page](https://github.com/tofu-gh/DiscoRead/releases):

| System | File |
|---|---|
| Mac with Apple silicon (M1 or later) | `discoread-macos-arm64.zip` |
| Intel Mac | `discoread-macos-x64.zip` |
| Windows | `discoread-windows-x64.exe` (`discoread-windows-arm64.exe` for ARM PCs) |
| Linux | `discoread-linux-x64.zip` (`discoread-linux-arm64.zip` for ARM) |

- **Mac:** open the zip to get `discoread`, then double-click it. macOS says it can't verify the file: click **Done**. On macOS 15 Sequoia or later, open **System Settings ▸ Privacy & Security**, click **Open Anyway** next to `discoread` and confirm. On macOS 14 or earlier, right-click `discoread`, choose **Open**, then **Open**. If you unzip a newer version over an older `discoread` and Terminal says `killed`, delete the old file first and unzip again.
- **Windows:** double-click the `.exe`. If SmartScreen warns you, choose **More info ▸ Run anyway**.
- **Linux:** unzip it and run `./discoread` in a terminal.

The helper then runs in a window, which has to stay open while you read. [Step 5](#step-5-optional-running-in-the-background) explains how to run it in the background instead.

</details>

#### Finish step 2

The first time, the helper asks for an optional **away-from-home address**. Press Return to skip it: you can add one later in [Step 4](#step-4-optional-reading-away-from-home). If Tailscale is running on the computer, the helper first offers to turn on Funnel ([Step 4b](#4b-tailscale-funnel) explains what it does). No is the default, so you can just press Return.

**What does the helper show?**

- **A 4-digit pairing code and an address:** pairing is open for 10 minutes. Go to [Step 3](#step-3-pair-them). If the code ran out, run the installed helper with `-code` for a new one: the end of the install message shows the exact command.
- **"DiscoRead is already open in another window"** or **"port 7732 is in use":** close the other DiscoRead window, or the program using that port, then run the line again.

### Step 3: Pair them

Make sure the e-reader is on the same Wi‑Fi as the computer.

1. On the e-reader, open a book, then go to **Tools ▸ Discord status ▸ Connect to computer…**
2. KOReader asks how to find your computer. **Which fits?**
   - **The e-reader is on the same Wi‑Fi as the computer:** choose **Search this Wi‑Fi**.
   - **Search didn't find it:** choose **Type its IP address** and enter the address the helper shows, such as `192.168.1.20`. This is common on Kindle, whose firewall blocks the search reply.
   - **The e-reader and computer both run Tailscale:** choose **Type its Tailscale address** and enter the computer's Tailscale name or address, such as `my-mac` or `100.101.102.103`. This works from anywhere, so you can skip Step 4.
3. Type the 4-digit code the helper shows.
4. KOReader asks for an optional **away-from-home address**. Press **Skip**, or enter one now (see [Step 4](#step-4-optional-reading-away-from-home)). If you gave the helper one in Step 2, or connected by Tailscale address, KOReader doesn't ask.

**"Pairing isn't open"?** For safety, pairing is only open for 10 minutes after you install or open the helper, and closes once an e-reader pairs. Run the installed helper with `-code` to reopen it (the install message shows the exact command), or close and reopen the helper window.

**"DiscoRead is not answering"?** Check that the helper is running (if you use a window, that it's still open), and that the e-reader and computer are on the same Wi‑Fi. On a Mac, check that `discoread` is allowed under **System Settings ▸ Network ▸ Firewall ▸ Options**.

#### Finish step 3

Open Discord on the computer. Your status shows the book within a few seconds, and updates as you read. It clears when you close the book or the device sleeps, and clears itself after 10 minutes without reading.

Go to [Step 4](#step-4-optional-reading-away-from-home).

### Step 4 (optional): Reading away from home

Your status updates while the e-reader is on the same Wi‑Fi as the computer. With [Tailscale](https://tailscale.com), it can also update when you read elsewhere. The computer still needs to be on, with Discord open.

**Do you want your status to update away from home?**

- **No:** go to [Step 5](#step-5-optional-running-in-the-background).
- **Yes, and my e-reader runs Android or BOOX:** go to [4a](#4a-tailscale-on-the-e-reader). Nothing is exposed to the internet.
- **Yes, and I have a Kobo, Kindle or PocketBook:** they have no official Tailscale app, so go to [4b](#4b-tailscale-funnel).

You've already paired at home, which matters: for safety, pairing never works over the internet. Once an away-from-home address is set, the plugin tries your home address first, and switches to the away-from-home address by itself when home isn't reachable.

**Where to enter the away-from-home address** (any of these works):

- **In KOReader:** go to **Tools ▸ Discord status ▸ Away-from-home address…**, or enter it when asked during pairing.
- **In the helper:** start it with `-setup` to be asked again. Every e-reader you pair afterwards gets the address automatically.

#### 4a. Tailscale on the e-reader

1. Install Tailscale on the computer and on the e-reader, signed in to the same account.
2. In the Tailscale app on the e-reader, find your computer's name or address, such as `my-mac` or `100.101.102.103`.
3. Enter it as the away-from-home address, such as `my-mac` or `100.101.102.103`. The port is added for you.

Go to [Step 5](#step-5-optional-running-in-the-background).

#### 4b. Tailscale Funnel

Funnel gives the helper a public HTTPS address, so the e-reader needs no Tailscale at all. It also lets your status show each book's own cover, even for books that can't be found online. Through Funnel, the helper only accepts status updates from e-readers you've already paired, refuses pairing, and doesn't reveal your computer's name.

1. **Is the computer a Mac?**
   - **Yes:** Funnel needs the open-source version of Tailscale, not the App Store app. Install it with `brew install tailscale`, then sign in.
   - **No:** install Tailscale from [tailscale.com](https://tailscale.com/download) and sign in.
2. Run the [install line from Step 2](#step-2-start-the-helper-on-your-computer) again. Because Tailscale is now running, the helper asks **Turn on Funnel for DiscoRead? [y/N]**. Type `y`.
3. The first time, Tailscale shows a link to approve Funnel for your account. Open it, approve, and come back to the terminal.
4. The helper shows your Funnel address, such as `https://my-mac.tail1234.ts.net`. Press Return to use it. Every e-reader you pair afterwards gets it automatically. For e-readers you've already paired, enter the same address in KOReader under **Tools ▸ Discord status ▸ Away-from-home address…**

To turn Funnel on yourself instead, run `tailscale funnel --bg 7732`, then run the install line again: the helper finds the address by itself.

Go to [Step 5](#step-5-optional-running-in-the-background).

To turn Funnel off:

```sh
tailscale funnel --https=443 off
```

### Step 5 (optional): Running in the background

**Did you use the install line in Step 2?**

- **Yes:** DiscoRead already runs in the background and starts by itself when you log in. You're done.
- **No, I downloaded the file:** while the helper runs in a window, closing that window stops your status. To run it without a window instead, close the helper window, then run the downloaded helper once with `-install`:
  - **Mac:** open **Terminal**, drag the `discoread` file into the window, type a space and `-install` after it, then press Return.
  - **Windows:** open **Command Prompt**, drag the `.exe` into the window, type a space and `-install` after it, then press Enter.
  - **Linux:** in the folder where you unzipped it, run `./discoread -install`.

  The helper copies itself to a permanent place, starts in the background, and shows your pairing code. You can delete the copy you downloaded.

From then on, DiscoRead starts when you log in. It also restarts if it stops, except on Windows, and installs updates by itself.

**Later on:**

- **To pair another e-reader:** run the installed helper with `-code`. It shows the pairing code and opens pairing for 10 minutes. The install message shows the exact command to copy.
- **To stop running in the background:** run the installed helper with `-uninstall`. Your pairings are kept.

| System | Installed helper | Started by | Log |
|---|---|---|---|
| Mac | `~/Library/Application Support/DiscoRead/discoread` | a LaunchAgent | `~/Library/Logs/DiscoRead.log` |
| Windows | `%LOCALAPPDATA%\DiscoRead\discoread.exe` | a startup entry | `%APPDATA%\DiscoRead\discoread.log` |
| Linux | `~/.local/bin/discoread` | a systemd user service | `~/.config/DiscoRead/discoread.log` |

## Settings

Everything is under **Tools ▸ Discord status**:

- **Show reading on Discord:** pause or resume your status.
- **Hide book title and author:** shows only "Reading a book" and your progress.
- **Away-from-home address:** the optional Tailscale address from [Step 4](#step-4-optional-reading-away-from-home).
- **Disconnect:** unpairs this e-reader.
- **Check for updates** and **Check for updates automatically:** see [Updating](#updating).

To unpair every e-reader from the computer, run the helper once with `-forget-devices`.

## Updating

Both parts update themselves from this repository's releases, betas included.

- **Plugin:** once a day, when Wi‑Fi is already on, KOReader checks for a newer version and asks before updating. It downloads the new files, checks them, replaces the old ones, then offers to restart KOReader. To check now, go to **Tools ▸ Discord status ▸ Check for updates**. To stop the daily check, turn off **Check for updates automatically** in the same menu.
- **Helper:** in the background, it installs updates by itself, checking once a day. Running the [install line](#step-2-start-the-helper-on-your-computer) again also updates it. In a window, each time it starts, it checks for a newer version and asks **Update now? [Y/n]**. It verifies the download against the release's checksums, replaces itself and restarts. To update on demand, run it with `-update`.

Update both parts when you can. Your pairing and settings are kept.

## Privacy and security

**What others can see**

- Your Discord status is visible to everyone who can see your Discord profile. To show only your progress, turn on **Hide book title and author** in KOReader.
- On your home Wi‑Fi, the plugin and helper talk over plain HTTP. Someone else on the same network could see which book you're reading, but couldn't take over your pairing. Over Tailscale, everything is encrypted.

**Pairing**

- Pairing only works on your home network or over Tailscale, never over the internet.
- Pairing is only open for 10 minutes: after you open the helper in a window, after `-install`, or after `-code`. It closes as soon as an e-reader pairs, and after 5 wrong codes.
- While pairing is closed, the helper doesn't answer searches on the network, and doesn't reveal your computer's name. On shared Wi‑Fi, it stays out of sight.
- Each e-reader gets its own random key. The e-reader signs every request with it, so the key itself never crosses the network. KOReader builds too old to sign send the key instead.
- The helper's settings file holds only a hash of each key, and only your user account can read it.
  - Windows: `%AppData%\DiscoRead\config.json`
  - macOS: `~/Library/Application Support/DiscoRead/config.json`
  - Linux: `~/.config/DiscoRead/config.json`

**What leaves your devices**

- The plugin sends the book's title, authors, ISBN and your progress only to your helper.
- **Covers from the book itself:** when the helper has a Tailscale Funnel address ([Step 4b](#4b-tailscale-funnel)), the plugin sends the book's own cover once, and the helper shows it to Discord from a random address on that Funnel address. Nothing goes to an outside service. The helper redraws each cover as a fresh PNG, keeps only the 20 most recent in memory, and forgets them when it stops. Anyone with the address can open it, just as anyone who sees your status can see the cover.
- **Covers found online:** otherwise, the helper sends the title, first author and ISBN to Open Library, Google Books and Apple Books, and only uses a result whose title and author match. Discord then loads that cover through the wsrv.nl image proxy, which pads it to Discord's square frame. Run the helper with `-covers off` to stop these lookups.
- Hiding the title stops both kinds of cover.
- Both parts check GitHub for updates. They send nothing about you or your reading.
- The helper's log never contains book titles.

**Updates**

- The plugin downloads updates only from this repository on GitHub, over HTTPS, checking certificates against KOReader's built-in list. If a KOReader build has no such list, the plugin doesn't update itself. Each new file is checked before any old one is replaced.
- The helper downloads updates only from GitHub, over HTTPS, and installs a download only if it matches the release's checksums.

**Battery**

- The plugin never turns on Wi‑Fi by itself.
- It sends at most one update every 30 seconds while you turn pages, and stays quiet for 5 minutes if the computer can't be reached.

## For maintainers: building a release

Users never create a Discord application. The maintainer creates one, once, and its ID is built into every release download. The ID isn't secret: it only tells Discord which name and image to show.

The status title comes from the application's name. Discord adds its own "Playing" in front, because it has no "Reading" activity type. With the application named `Reading`, statuses read "Playing **Reading**".

1. Create the application at <https://discord.com/developers/applications> and name it `Reading`.
2. Under **Rich Presence ▸ Art Assets**, upload an image with the key `koreader`. It's shown when no cover is found, or when the title is hidden.
3. To publish a release, add the application ID as a repository variable named `DISCORD_CLIENT_ID` (**Settings ▸ Secrets and variables ▸ Actions ▸ Variables**). Then raise the version in all three places it appears (`companion/server.go`, and `discoread.koplugin/main.lua` and `_meta.lua`) and run the **Release** workflow from the **Actions** tab. It tests, builds every download, and publishes the release.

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
| `-install` | Runs DiscoRead in the background, starting at login. See [Step 5](#step-5-optional-running-in-the-background). |
| `-uninstall` | Stops running in the background. Pairings are kept. |
| `-code` | Shows the pairing code, and opens pairing for 10 minutes. |
| `-covers off` | Stops looking up covers online. Covers from the book itself, through Funnel, are still used. `-covers on` turns lookups back on. |
| `-setup` | Asks for the away-from-home address again. |
| `-update` | Installs the newest version, if there is one. |
| `-no-update-check` | Doesn't check for a newer version at startup. |
| `-remote <address>` | Sets the away-from-home address without asking. `-remote none` removes it. |
| `-forget-devices` | Unpairs every e-reader, then exits. |
| `-allow-local-pairing` | Allows pairing from the same computer, for KOReader on Linux or macOS. Don't combine it with Funnel. |
| `-port <n>` | Uses a different port than 7732. |
| `-client-id <id>` | Sets the Discord application ID, for builds without one. |
