Beta. Setup now asks how to connect, and offers the optional away-from-home address along the way.

### Changes

- **KOReader:** **Connect to computer…** now asks how to find your computer: search this Wi‑Fi, type its IP address, or type its Tailscale address. After pairing, it offers to add an away-from-home address. You can skip this, and it isn't asked when one is already set or when you connected by Tailscale.
- **Helper:** the first time it starts in a terminal, it asks for an optional away-from-home address and shows the computer's Tailscale address when Tailscale is running. Press Return to skip. Run it with `-setup` to be asked again.
- **README:** setup is now a guided path that branches by e-reader, computer and connection type.

**Update both parts:** replace the `discoread.koplugin` folder on your e-reader and restart KOReader, and replace the helper on your computer. Your pairing is kept.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
