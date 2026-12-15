Beta. The helper can now run in the background.

### New

- **Run in the background:** run the helper once with `-install`. It copies itself to a permanent place and starts without a window whenever you log in. On Mac and Linux it also restarts if it stops. You can close the window and delete the downloaded copy. Setup step 5 in the README walks through it.
- **`-code`** shows the pairing code of the helper running in the background, for pairing another e-reader.
- **`-uninstall`** stops running in the background. Your pairings are kept.
- In the background, the helper installs updates by itself, checking once a day.

### Fixes

- The helper no longer asks questions when nobody can answer them, for example when it's started at login.

### Updating

If you have 0.1.3, the plugin and helper offer this update themselves. From 0.1.2 or earlier, replace the `discoread.koplugin` folder on your e-reader and the helper on your computer by hand. Your pairing is kept.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
