Beta. Better covers on your Discord status.

### New

- **Covers from the book itself:** if your helper has a Tailscale Funnel address (README, Step 4b), the plugin now sends the book's own cover once, and your status shows it. This works even for books that can't be found online. The cover goes only to your helper, which shows it to Discord from a random address and keeps just the 20 most recent, in memory.
- **Better online cover search** for everyone else:
  - searches with the first author, not a list of all of them
  - ignores capitals, accents and stray punctuation, so "HIS BLACK TONGUE." finds "His Black Tongue" and "Lüthi" finds "Luthi"
  - adds Google Books as a source
  - tries the title alone when title and author find nothing, but only uses a result by the same author, so it never shows another book's cover

### Privacy

Cover lookups now also go to Google Books. As before, only the title, first author and ISBN are sent, and `-covers off` stops lookups. Hiding the title stops covers of both kinds. See **Privacy and security** in the README.

### Updating

From 0.1.3 or later, both parts offer this update themselves. Update both: the plugin sends covers, and the helper shows them.

### Downloads

- **E-reader:** `discoread.koplugin.zip`
- **Mac with Apple silicon (M1 or later):** `discoread-macos-arm64.zip`
- **Intel Mac:** `discoread-macos-x64.zip`
- **Windows:** `discoread-windows-x64.exe` (`-arm64` for ARM PCs)
- **Linux:** `discoread-linux-x64.zip` (`-arm64` for ARM)

Setup steps are in the [README](https://github.com/tofu-gh/DiscoRead#setup-about-two-minutes). `SHA256SUMS.txt` lists checksums for every file.

Please [open an issue](https://github.com/tofu-gh/DiscoRead/issues) if something doesn't work on your device.
