![Sablin PC Detector logo](assets/logo-256.png)

# Sablin PC Detector

Sablin PC Detector is the open-source desktop companion for the [Sablin Index model picker](https://sablin.tech/index). It fills in the hardware fields used to recommend builds of open-weight AI models.

## Detect my PC

1. In **My PC** on Sablin Index, click **Detect my PC**.
2. Open the download once and confirm installation if Windows asks. On macOS or Linux, extract the archive first. On Linux, launch the extracted `sablin-pc-detector` binary in an XDG desktop session.
3. Keep the picker tab open. The installer copies the app into your user account, registers the `sablin-pc:` link, and waits for that tab to request a scan. The form fills when the scan completes.
4. On subsequent visits in the same browser profile, click **Detect my PC** to run another scan. If the browser asks for permission to open the app or access the loopback connection, allow it. In a new browser profile, choose **Use installed detector** to reconnect.

Installation does not need administrator rights. You can edit the hardware fields before requesting recommendations. Missing measurements stay blank. The reported disk is the user home volume, and shared GPU memory is left out of the dedicated VRAM field.

| Platform | Release asset |
|---|---|
| Windows 10 or 11, x64 or ARM64 | `windows-amd64.exe` or `windows-arm64.exe` |
| macOS, Apple silicon or Intel | `macos-universal.zip` |
| Linux desktop, x64 or ARM64 | `linux-amd64.tar.gz` or `linux-arm64.tar.gz` |

Preview assets have explicit preview names. Windows previews are unsigned and may be blocked by Windows security policies. macOS previews are for local testing.

## Uninstall

Use your ordinary desktop account. The detector removes its own installation and handler. The browser may remember a previous successful scan. If so, use the download or retry controls when you next open the picker.

- **Windows.** In PowerShell, use a separate copy of the downloaded installer, outside the installed directory. Adjust the filename for ARM64 when needed.

  ```powershell
  $uninstall = Start-Process -FilePath '.\windows-amd64.exe' -ArgumentList '--uninstall' -Wait -PassThru
  $uninstall.ExitCode
  ```

  Exit code 0 means the removal completed. If it returns an error, close any active scan and try again from the downloaded copy.

- **macOS.** Close the detector, then run its installed executable from Terminal.

  ```sh
  "$HOME/Applications/Sablin PC Detector.app/Contents/MacOS/sablin-pc-detector" --uninstall
  ```

- **Linux.** Close the detector, then run its installed executable from a terminal.

  ```sh
  "${XDG_DATA_HOME:-$HOME/.local/share}/sablin/pc-detector/sablin-pc-detector" --uninstall
  ```

## Build from source

The Go module uses the standard library. Run `go test ./...` on the target OS. Run `go run . --print-profile` to print the local profile without installing or registering the helper.

Build archives with Go 1.24 or newer and Python 3.10 or newer. The packaging script fetches the pinned `go-winres` tool at build time to add Windows version metadata.

```sh
python build.py --version 0.1.0-preview.1 --output dist/unsigned --preview-macos
```

For code signing and production packaging, see the [release guide](RELEASING.md).

## Code signing policy

Read the [code signing policy](CODE_SIGNING.md) and [privacy notice](PRIVACY.md). The project is released under the [MIT License](LICENSE).

Made by **SABLINxHODATOVICH**.
