Beta. Setup can turn on Tailscale Funnel for you.

### New

- **Setup offers to turn on Funnel.** When Tailscale is running on the computer but Funnel isn't on yet, the helper asks **Turn on Funnel for DiscoRead? [y/N]**. Answer `y` and it runs Tailscale's own Funnel command, shows Tailscale's approval link the first time, and saves the new `https://…ts.net` address. No is the default, because Funnel gives the helper a public address.
- **Adding Funnel later** is now: install Tailscale, then run the install line again. Rerunning it keeps any address you already saved if you answer no.

As in 0.1.7, one line installs or updates the helper:
- **Mac or Linux**, in Terminal: `curl -fsSL https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.sh | sh`
- **Windows**, in PowerShell: `irm https://raw.githubusercontent.com/tofu-gh/DiscoRead/main/install.ps1 | iex`

### Updating

From 0.1.3 or later, both parts offer this update themselves. Only the helper changed; the plugin's version number goes up to match.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
