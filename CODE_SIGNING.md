# Code signing policy

## Signing provider

The project plans to use the following attribution for Windows releases once accepted into the programme.

> Free code signing provided by [SignPath.io](https://signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

The signer shown by Windows will be **SignPath Foundation**. The first public preview is identified as unsigned. Signing status and checksums are listed on each release.

## Project roles

- **Authors and committers.** SABLIN and HODATOVICH, the project maintainers.
- **Reviewers.** Project maintainers review proposed changes, including the build and release workflows.
- **Signing approvers.** Project maintainers verify the source revision, release version, build output and intended Windows assets before manually approving each signing request.

Maintain multi-factor authentication on GitHub and SignPath. Assign the corresponding roles to the maintainers' accounts during setup.

## What we sign

Only the two Windows executables built by a GitHub-hosted workflow from source in this repository. No third-party binaries are submitted for signing. The two executables embed the product name **Sablin PC Detector** and the same product version. The release workflow checks those fields, the signer and the timestamp before publishing checksums for the signed files.

See the [Privacy notice](PRIVACY.md) for what the detector reads and when the website receives hardware values. Report security issues to **hello@sablin.tech**.
