# Security Policy

## Reporting a vulnerability

Please report suspected vulnerabilities privately via GitHub's "Report a
vulnerability" flow on this repository (Security → Advisories), or by opening a
private draft. Do **not** open a public issue for security bugs.

We aim to acknowledge reports within a few days.

## Threat model notes

Lantern is a local security-testing tool that installs a local root CA and
performs TLS man-in-the-middle on traffic you choose to route through it.

- The CA private key is stored with `0600` permissions in the app data
  directory and is unique per install. Treat it as a secret: anyone with the CA
  key can mint trusted certificates on your machine.
- The proxy binds to `127.0.0.1` by default and should not be exposed to
  untrusted networks.
- Lantern performs no telemetry and makes no network calls other than the
  traffic you proxy.

## Supported versions

Lantern is pre-release. Security fixes land on `main`.