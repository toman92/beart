# Security

## Supported versions

Security fixes target the latest release on the default branch. Older tags may not receive backports.

## Reporting a vulnerability

**Do not** open a public GitHub issue for security bugs.

### Preferred: GitHub private vulnerability reporting

1. Open [Report a vulnerability](https://github.com/toman92/beart/security/advisories/new) on this repository.
2. Or use **Security → Advisories → Report a vulnerability** once [private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability) is enabled on the repo.

If that page is unavailable, the maintainers have not finished enabling private reporting — use a private channel listed on the repository Security / About page instead of a public issue.

### What to include

- What you found and how to reproduce it
- Affected version or commit if known
- Impact (data exposure, auth bypass, DoS, etc.)

We will acknowledge the report and work on a fix before any public disclosure.

### Maintainer: enable private reporting (GitHub UI)

GitHub only shows **Private vulnerability reporting** for **public** repositories ([docs](https://docs.github.com/en/code-security/security-advisories/working-with-repository-security-advisories/configuring-private-vulnerability-reporting-for-a-repository)). While the repo is private you will only see Dependabot / dependency-graph options on the Advanced Security page — that is expected.

After you make `toman92/beart` public:

1. Open **Settings → Advanced Security** (or Code security): https://github.com/toman92/beart/settings/security_analysis
2. Under **Private vulnerability reporting**, click **Enable**
3. Confirm https://github.com/toman92/beart/security/advisories/new works for someone who is not a collaborator
4. Optionally add a security contact under the repository **About** / Security policy and mirror it here

Until then, keep `SECURITY.md` in the repo so the policy ships with the first public push; enable the toggle as soon as the repo is public.

CLI equivalent (public repo, admin):

```bash
gh api -X PUT repos/toman92/beart/private-vulnerability-reporting
```

## License note

Beart is licensed under **GPL-3.0-only**. Security fixes and disclosure timing are independent of the copyleft license; reporters should still use private channels above.

## Hardening notes (operators)

- Keep token and key files mode `0600`; directories `0700`
- Prefer TLS 1.3 to `beart-server`; the binary refuses plaintext remote listen
- Bind `beart-server` to loopback or a Tailscale/private IP — not “all interfaces” on a home LAN unless intentional
- Use **agent** tokens for MCP; keep human/bootstrap-user tokens off cloud hosts and CI
- After promote, run one writer only — see [docs/migrate.md](docs/migrate.md)
- Do not commit `deploy/tls/*`, `.env`, or `*.token` files (see `.gitignore`)

Product security model overview: [docs/security.md](docs/security.md).
