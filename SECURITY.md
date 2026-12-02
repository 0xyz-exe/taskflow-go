# Security Policy

## Reporting
Report vulnerabilities privately through GitHub Security Advisories for this repository once available. Do not include real credentials or personal data in issues.

## Implemented controls
Strict JSON decoding; bounded request payload; parameterized SQL; allowlisted sort columns; positive IDs; safe DOM text rendering; same-origin by default; security headers; rate limiting; request timeouts; loopback bind; generic internal errors; server-side timestamps.

## Limitations
Authentication and authorization are absent. Rate limiting is process-local and IP-based; it is not suitable as the only public abuse control. No trusted proxy support or CORS configuration is implemented. SQLite persistence and operational backup/restore are the operator's responsibility. Do not expose the writable API on a public network.
