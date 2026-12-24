# Code signing setup

FreedomXMR's build signs releases automatically once these GitHub Actions
secrets exist in **fxdigital-ai/FreedomXMR → Settings → Secrets and variables
→ Actions → Repository secrets**. Until then, builds still succeed and are
simply unsigned. You can set up macOS and Windows independently.

Never commit any of these values to the repository.

## macOS: Developer ID + notarization

Needs an Apple Developer Program membership ($99/year) for the organization.

1. **Developer ID Application certificate.** In Xcode (Settings → Accounts →
   Manage Certificates → + → *Developer ID Application*) or at
   developer.apple.com → Certificates. Only the Account Holder can create it.
2. Export it **with its private key** from Keychain Access as a `.p12` with a
   strong password.
3. **App Store Connect API key for notarization.** App Store Connect → Users
   and Access → Integrations → App Store Connect API → Team Keys → +.
   Role: *Developer*. Download the `.p8` (only possible once). Note the Key ID
   and the Issuer ID shown on that page.

| Secret | Value |
|---|---|
| `APPLE_DEVELOPER_ID_CERT_P12_BASE64` | `base64 -i cert.p12` output (one line) |
| `APPLE_DEVELOPER_ID_CERT_PASSWORD` | the `.p12` password |
| `APPLE_TEAM_ID` | 10-character Team ID (developer.apple.com → Membership) |
| `APPLE_NOTARY_KEY_ID` | the API key's Key ID |
| `APPLE_NOTARY_ISSUER_ID` | the Issuer ID (a UUID) |
| `APPLE_NOTARY_KEY_P8_BASE64` | `base64 -i AuthKey_XXXX.p8` output (one line) |

## Windows: Azure Trusted Signing

1. In Azure, create a **Trusted Signing account** and complete **identity
   validation** for the organization (public trust). Then create a
   **certificate profile** of type *Public Trust*.
2. Create an **app registration** (Microsoft Entra ID → App registrations) with
   a **client secret**.
3. On the Trusted Signing account, give that app the role
   **Trusted Signing Certificate Profile Signer** (Access control (IAM) → Add
   role assignment).

| Secret | Value |
|---|---|
| `AZURE_TENANT_ID` | Directory (tenant) ID of the app registration |
| `AZURE_CLIENT_ID` | Application (client) ID |
| `AZURE_CLIENT_SECRET` | the client secret **value** |
| `AZURE_TRUSTED_SIGNING_ENDPOINT` | the account's region endpoint, e.g. `https://eus.codesigning.azure.net/` |
| `AZURE_TRUSTED_SIGNING_ACCOUNT` | Trusted Signing account name |
| `AZURE_TRUSTED_SIGNING_PROFILE` | certificate profile name |

## Check it worked

Signing secrets are used only on trusted release refs: the `release` branch
and `v*` tags. Pull requests, `main`, and other untrusted runs never receive
the Apple or Azure secrets, and they produce unsigned builds.

Push to the `release` branch (or a `v*` tag), open the run in the Actions tab
and look for:

- macOS jobs: `codesign --verify` passes and `spctl` prints
  `source=Notarized Developer ID`. The DMG is mounted and checked so it
  contains only `FreedomXMR.app` and the Applications symlink.
- Windows job: the *Sign executables* and *Sign MSI* steps run instead of
  being skipped.

Publish by pushing to the `release` branch (version from `VERSION`).
