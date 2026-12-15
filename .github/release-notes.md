Beta. DiscoRead can now update itself.

### New

- **Plugin updates:** once a day, when Wi‑Fi is already on, the plugin checks for a newer version and asks before updating. It downloads and checks the new files, replaces the old ones, then offers to restart KOReader. You can also check any time under **Tools ▸ Discord status ▸ Check for updates**, and turn off the daily check in the same menu.
- **Helper updates:** each time the helper starts in a window, it checks for a newer version and asks **Update now? [Y/n]**. It verifies the download against this release's checksums before replacing itself. Run it with `-update` to update on demand, or `-no-update-check` to skip the check.

### Updating to 0.1.3

Earlier versions can't update themselves, so update by hand one last time: replace the `discoread.koplugin` folder on your e-reader and restart KOReader, and replace the helper on your computer. Your pairing is kept. From now on, updates come to you.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
