Beta. One line installs the helper.

### New

- **One-line install** on the computer:
  - **Mac or Linux**, in Terminal: `curl -fsSL https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.sh | sh`
  - **Windows**, in PowerShell: `irm https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.ps1 | iex`

  It downloads the newest helper, checks it against `SHA256SUMS.txt`, and sets it to run in the background at login. There's no Gatekeeper or SmartScreen warning to click through, and no window to keep open. Running it again updates DiscoRead and keeps your pairings.
- **Finds your Funnel address by itself:** when Tailscale Funnel already passes to the helper, setup shows the `https://…ts.net` address and Return uses it. Turned Funnel on later? Run the install line again and it offers the address once.
- **Reinstalling just works:** `-install` now replaces a copy already running in the background, with no `-uninstall` first.

### Fixed

- On Windows, `-uninstall` run from the installed helper no longer stops itself partway through.

### Updating

From 0.1.3 or later, both parts offer this update themselves. The plugin only changes its version number, so updating the helper matters most.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
