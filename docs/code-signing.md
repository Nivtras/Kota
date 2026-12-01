# Code signing (SignPath)

Kota's releases are built by GitHub Actions. Code signing them is free for open source
projects through [SignPath.io](https://about.signpath.io), with a certificate issued by
[SignPath Foundation](https://signpath.org). A signed `Kota.exe` shows *SignPath Foundation* as
its publisher, and Windows SmartScreen stops warning once the certificate has built up reputation.

## How it works in CI

`.github/workflows/ci.yml`, on a pushed `vX.Y.Z` tag:

1. **build** builds `Kota.exe` and uploads it as the `Kota.exe` workflow artifact.
2. **sign** sends that artifact to SignPath (`signpath/github-action-submit-signing-request`) and
   waits up to an hour for the request to be **approved by hand on signpath.io**. It then checks
   the signature with `Get-AuthenticodeSignature` and uploads `Kota.exe-signed`.
3. **release** packages the signed exe (the unsigned one if signing isn't set up), computes the
   SHA-256 sums from it and publishes the release.

Signing is skipped (and releases stay unsigned) until the `SIGNPATH_ORGANIZATION_ID` repository
variable is set. If a signing request is rejected or not approved within the hour, the sign job
fails and no release is published; push the tag again (delete it first) or rerun the workflow.

## Setting it up (once)

1. **Two-factor authentication** must be on for the GitHub account (and later the SignPath
   account): github.com → Settings → Password and authentication.
2. **Apply** at <https://signpath.org/apply> with:
   - Project: Kota — <https://github.com/Nivtras/Kota>, MIT license.
   - Download page: <https://github.com/Nivtras/Kota/releases>.
   - What it does: a Windows taskbar widget that shows AI coding tools' usage limits.
   - Build: GitHub Actions on GitHub-hosted runners (`.github/workflows/ci.yml`), Go + Wails,
     one artifact, `Kota.exe` (a PE file).
   - Team: one maintainer, Nivtras (author, reviewer and approver).
3. After approval SignPath creates the organization and the project. In SignPath:
   - Project slug **Kota**, signing policy slug **release-signing** (the names CI uses; change
     them in `ci.yml` if yours differ).
   - Link the predefined trusted build system **GitHub.com** to the project.
   - Artifact configuration (the uploaded artifact is a ZIP holding `Kota.exe`):

     ```xml
     <artifact-configuration xmlns="http://signpath.io/artifact-configuration/v1">
       <parameters>
         <parameter name="version" required="true" />
       </parameters>
       <zip-file>
         <pe-file path="Kota.exe" product-name="Kota" product-version="${version}">
           <authenticode-sign />
         </pe-file>
       </zip-file>
     </artifact-configuration>
     ```

   - Create an API token for a user with *submitter* rights on the signing policy.
4. In the Kota repository → Settings → Secrets and variables → Actions:
   - secret **SIGNPATH_API_TOKEN**: the API token;
   - variable **SIGNPATH_ORGANIZATION_ID**: the organization ID.
5. Remove "(application in progress …)" from the *Code signing policy* section of the README.

## Each release

Push the tag as usual, then approve the signing request on signpath.io (SignPath e-mails the
approvers; the request link is also in the sign job's log). The release appears a few minutes
after the approval.

The SHA-256 sums in the release notes are those of the signed files, so *Update now* and the winget
manifest keep working.
