# Security

Please do not report vulnerabilities in public issues.

Report them privately through GitHub: **Security → Report a vulnerability** on
this repository. If you cannot use that, email hello@queryflow.studio with
"security" in the subject.

Include what you found, how to reproduce it, and what an attacker could do
with it. You will get an acknowledgement within a few days. Please give us a
reasonable chance to ship a fix before disclosing publicly.

## Scope

In scope:

- the desktop app and the `core` sidecar in this repository
- the hosted service at `api.queryflow.studio` that the app uses for sign-in
  and AI features
- the update feed: anything that would let an update be installed that was
  not signed with the official key

Out of scope: builds not distributed from the official releases page, and
findings that need an already-compromised machine.

Please do not test against other people's accounts or data. Use your own
account.
