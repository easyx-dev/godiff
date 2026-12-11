// The configuration of the app, read by `go tool mygo` with Bun or Node.js
// 22.6 and later. The app has no frontend, so it needs no npm packages, and
// this file exports the configuration instead of importing defineConfig
// from mygo-cli.
//
// Signing and notarization happen only when CI provides the certificate and
// the notary credentials: without them a local build is signed ad hoc, as
// on other machines.
import { readFileSync } from "node:fs";

const { version } = JSON.parse(
  readFileSync(new URL("./version.json", import.meta.url), "utf8"),
);

const signingIdentity = process.env.MACOS_SIGNING_IDENTITY;
const notaryKeychain = process.env.NOTARY_KEYCHAIN;
const windowsCertificate = process.env.WINDOWS_CERTIFICATE_FILE;

export default {
  name: "Godiff",
  identifier: "dev.easyx-dev.godiff",
  version,
  copyright: "© 2026 easyx-dev",
  icon: "internal/app/icon.png",
  i18n: { dir: "locales", source: "en" },
  main: "./cmd/godiff",
  out: "build",
  updates: {
    publicKey: "eg/q0IHrD5OjeFYzPTDB+Bg4la/5XFE9LjV42rMxMcs=",
    github: "easyx-dev/godiff",
  },
  macos: {
    icon: "icon/Assets.car",
    ...(signingIdentity
      ? {
          signingIdentity,
          ...(notaryKeychain
            ? { notarize: { keychainProfile: "notary", keychain: notaryKeychain } }
            : {}),
        }
      : {}),
  },
  windows: windowsCertificate ? { certificate: windowsCertificate } : {},
  linux: {
    maintainer: "easyx-dev <easyx-dev@users.noreply.github.com>",
    comment: "A native Git diff viewer",
    categories: ["Development"],
    command: "godiff",
  },
};
