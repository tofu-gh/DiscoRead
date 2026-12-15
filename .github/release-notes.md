Beta. Fixes two setup problems in the helper.

### Fixes

- **No pairing code when the helper can't start.** If another program is already using port 7732, such as a second copy of DiscoRead, the helper now says so and waits for you to close it. Before, it showed a pairing code and then quit, so pairing failed for no visible reason.
- **The right address to type.** The helper now shows the address of the network the computer actually uses. Before, it could show the address of a virtual network, such as one created by a VM, Docker or a VPN, which the e-reader can't reach.

### Downloads

- **E-reader:** `discoread.koplugin.zip` (unchanged since 0.1.0)
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
