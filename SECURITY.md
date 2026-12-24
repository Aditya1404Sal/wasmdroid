# Security

## Report a problem privately

Use GitHub's private vulnerability reporting: open the repository's Security tab and choose Report a vulnerability.
That keeps the report between you and the maintainer until it is fixed.

If you cannot use GitHub, write to conduct@wasmdroid.dev and put "security" in the subject. Do not put a vulnerability in
a public issue, a pull request or a discussion.

## What is in scope

- The page at wasmdroid.dev (the code of the `unkernel/` submodule under `web/`).
- The Worker (`worker/`): the session cookie, the files' access check, the Wisp route, and the rooms for Share and for
  the AI link.
- The relay's programs (`relay/`): `wasmdroid-relay`, and the scripts `relay.sh`, `relay.ps1`, `agent.sh` and
  `agent.ps1` that fetch and check them.

Two parts of a report help most: the steps that show it, and the browser, computer and release (the page's version,
under What's new) it was seen on.

## What is not in scope

- The Android system inside the phone and the apps in it: they are LineageOS, microG and the F-Droid apps listed under
  Legal, each with its own project. A problem in how wasmdroid runs them is in scope.
- Reports that need the owner of the phone to give an attacker the link, the check words and an Accept: the AI link
  does what it says once a person accepts it.

## Supported releases

The newest release of wasmdroid.dev, and the newest relay programs the site serves.
