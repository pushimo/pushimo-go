# Security policy

## Reporting a vulnerability

Please do not open a public issue for security problems.

E-mail **support@pushimo.com** with:

- a description of the issue and its impact,
- steps to reproduce, or a proof of concept,
- the SDK version and runtime you used.

We acknowledge reports within 3 working days and keep you informed until a fix is released.
Please give us reasonable time to fix the issue before any public disclosure.

## Supported versions

Security fixes are released for the latest minor version of the current major version.

## Handling API keys

- Keep API keys (`pak_live_…`) on servers, scripts and CI secrets. Never ship them to a browser or a mobile app.
- Read the key from an environment variable (`PUSHIMO_API_KEY`) or your secret manager.
- If a key leaks, rotate or revoke it in the pushimo.com dashboard. A rotated key keeps working for 24 hours.
- The SDK never logs the key and redacts it from debug output.
