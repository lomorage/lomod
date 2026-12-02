---
name: release-lomod
description: Pull the latest lomorage/lomod code and build, sign, notarize, publish, and verify a lomod release for macOS. Use when asked to release lomod from the Mac workstation.
---

# Release lomod

Follow `docs/releasing.md` and `scripts/release-all.sh` from the lomod checkout. A macOS release publishes both Apple Silicon and Intel bundles, then updates the homepage release manifest.

## Before building

- Read the repository `AGENTS.md` and release documentation. Check `git status`, fetch `origin`, and fast-forward `main` when there are no tracked local changes. Preserve untracked files and never reset or clean the user's working tree.
- Confirm that the intended commit is pushed and its `CI` workflow passed. Inspect the run's workflow name, branch, exact head SHA, completed state, and success conclusion. If the release script's CI query does not find a manually dispatched run, independently verify the successful run on GitHub and confirm the checkout is clean and exactly matches `origin/main` before using the script's documented `SKIP_CI_CHECK=1` override. Record the reason in the release notes or status.
- Check the sibling `../homepage` checkout is on `master`, fetch and fast-forward it, and confirm the working tree is clean before release. The release script synchronizes installer files, runs homepage tests, updates `static/release.json`, and pushes the manifest commit.
- Verify the existing signing identity and notarytool profile. Use Go 1.21.13 from `/opt/homebrew/opt/go@1.21/bin`, with `/Users/bytedance/go/bin` on `PATH` for `rice`.
- Run `bash scripts/release-all.sh --only macos --dry-run` to confirm the plan, then run `bash scripts/release-all.sh --only macos` with the configured toolchain and cache settings.

## Build, sign, and notarize

- The release script builds and signs both architectures, checks the bundled libvips AVIF decode, submits each distribution to Apple notarization, and waits for acceptance before publishing.
- Verify each notarization result. For an interrupted or uncertain submission, inspect `xcrun notarytool history --keychain-profile "$(cat .macos-notary-profile)"` and the submission log before retrying. A transient keychain lookup failure does not by itself mean credentials must be replaced. Retry with proper keychain and network access, and never print or request secrets.
- Verify archive checksums and Developer ID signatures. Run the repository's setup-page smoke test against both built bundles using isolated temporary data and a free local port when practical.
- If one architecture was accepted before a failure, retain its signed bundle, version, and checksum. Resume publication using that exact artifact. Do not rebuild it or create a duplicate GitHub release.

## Publish and verify deployment

- Confirm the GitHub Release contains both architecture tarballs and their `.sha256` files. The release tag uses the Apple Silicon version.
- Wait for the homepage deployment triggered by the release manifest commit. Check the GitHub Pages workflow for that exact homepage commit. If GitHub Actions is delayed, inspect service status and keep checking the queued or running deployment.
- Fetch `https://lomorage.com/release.json` after deployment and verify both macOS keys contain the expected versions, URLs, and checksums. Download both public GitHub assets and verify their SHA-256 checksums against the manifest.
- Report the released commit, versions, notarization, release link, and live manifest verification. Distinguish a pushed homepage commit from a completed live deployment.
