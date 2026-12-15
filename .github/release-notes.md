Beta. A security and privacy release. Update both parts.

### Security

- **Signed requests:** each e-reader signs its requests with its key, so the key never crosses the network. Someone else on your Wi‑Fi can no longer copy it.
- **Pairing opens only when you ask:** for 10 minutes after you open the helper in a window, after `-install`, or after `-code`. It closes as soon as an e-reader pairs, and after 5 wrong codes. Guessing the code is no longer practical.
- **Quiet on shared networks:** while pairing is closed, the helper doesn't answer searches and doesn't reveal your computer's name.
- **Checked updates:** the plugin downloads updates only from GitHub over HTTPS, checking certificates against KOReader's built-in list, and doesn't update itself if KOReader has no such list. The helper refuses update downloads from anywhere but GitHub.
- **Wrong clocks handled:** an e-reader with a wrong clock still gets through, because it corrects for the difference with the computer.

### Privacy

- The helper's log no longer contains book titles.
- Status updates no longer include the e-reader's model.
- New: run the helper with `-covers off` to stop looking up covers online.
- The README has a new **Privacy and security** section that lists exactly what leaves your devices.

### Updating

From 0.1.3 or 0.1.4, both parts offer this update themselves. Your pairing is kept. To pair another e-reader later, run the helper with `-code` to open pairing.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
