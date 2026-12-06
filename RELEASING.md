# Build and release

The public repository for this project is planned as `sablinpaul/sablin-pc-detector` on GitHub. Put the contents of this directory at that repository's root. The GitHub Actions workflows and SignPath files belong to this repository alongside the Go source.

## First public preview

1. Push the standalone source to the public repository and let **CI** finish. Confirm the repository shows the MIT license, [Code signing policy](CODE_SIGNING.md), [Privacy notice](PRIVACY.md), and installation and removal instructions.
2. Push the tag `v0.1.0-preview.1` from the reviewed commit. Create the `preview-publish` environment in GitHub and restrict who can publish.
3. Run **Unsigned preview** on the default branch and select the existing preview tag. Review the build artifact. To publish the prerelease, run the workflow with `publish_preview` enabled. The release includes the unsigned Windows files, archives for testing other platforms, and SHA-256 checksums. Publish the preview in the standalone GitHub repository.
4. Run the preview on test computers where the local execution policy permits it. Use the same Windows installer form for the preview and signed release. Keep preview names and download links separate from the public installation button.
5. Submit the repository and prerelease URLs to the [SignPath Foundation application](https://signpath.org/apply). SignPath requires an actively maintained, already released OSS project and reviews its provenance and public reputation. See the [foundation terms](https://signpath.org/terms).

## Configure SignPath

Once accepted, connect the public GitHub repository to the SignPath project using the [GitHub trusted build integration](https://docs.signpath.io/trusted-build-systems/github). Install the GitHub App for this repository and configure policies scoped to the project's trusted source and release workflow.

1. In SignPath, create an artifact configuration using [windows.xml](.signpath/windows.xml). It signs only `windows-amd64.exe` and `windows-arm64.exe`, checking the product name and version. Enable Authenticode timestamping in the signing configuration.
2. Set up separate test and production signing policies. Require manual approval for production requests and give the submitter token access only to the intended policy. Enable MFA for the maintainers and assign the roles in the [Code signing policy](CODE_SIGNING.md).
3. In the GitHub environments `signpath-test` and `signpath-production`, set the secret `SIGNPATH_API_TOKEN` and the variables below, using the policy and signer for each environment.

   | GitHub variable | Source |
   |---|---|
   | `SIGNPATH_ORGANIZATION_ID` | SignPath organization ID |
   | `SIGNPATH_PROJECT_SLUG` | SignPath project slug |
   | `SIGNPATH_ARTIFACT_CONFIGURATION_SLUG` | Slug assigned to `windows.xml` |
   | `SIGNPATH_SIGNING_POLICY_SLUG` | The environment's test or production policy slug |
   | `SIGNPATH_EXPECTED_SIGNER_SUBJECT` | Full Subject shown on the certificate designated for that policy |
   | `SIGNPATH_TEST_CERTIFICATE_BASE64` | Optional in the test environment only. The designated SignPath test certificate encoded as base64 DER, when it needs temporary trust on a hosted runner |

4. Run **Windows signing** manually for a test-only request. The workflow verifies the test result and uploads clearly named test artifacts.
5. When ready, push a stable tag such as `v0.1.0`. Approve the request in SignPath after reviewing the source revision and build. The workflow verifies both signatures, timestamps, PE metadata and checksums before publishing the Windows release.

## Sablin Index downloads

Release assets are served by Sablin Index after deployment. Copy the two verified production Windows files under their release names to the server's PC Detector data directory. Verify their hashes against the release's `SHA256SUMS.txt` before promoting them. The website expects these filenames and still uses the `sablin-pc://detect` / loopback v1 contract.

Build Linux archives from the same reviewed tag. For macOS, sign and notarize the universal app on a Mac with Developer ID and an existing Keychain profile, then verify the stapled ticket before publishing.

```sh
python build.py --version 0.1.0 --output dist/production --skip-windows \
  --macos-sign-identity "$APPLE_DEVELOPER_ID_IDENTITY" \
  --notary-profile "$APPLE_NOTARY_PROFILE"
cd dist/production
shasum -a 256 linux-amd64.tar.gz linux-arm64.tar.gz macos-universal.zip > SHA256SUMS-platforms.txt
```

Use the Linux archives and the notarized macOS archive from this build. Publish their checksums with the archives. The production Windows files come from the verified SignPath release.

On clean test accounts, check the first download and install, one-click repeat detection, the browser permission prompt, and uninstallation. Compare the RAM, dedicated VRAM, and free-disk values with the OS. Verify that cancelling detection leaves manual edits in the picker.
