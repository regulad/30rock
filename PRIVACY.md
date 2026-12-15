# 30rock privacy policy

*Effective 15 December 2026. Publisher: Parker Wahle, regulad@regulad.xyz.*

30rock is a program for the computer that runs vMix. It reads when the frames going into vMix were rendered from srtrelay-sync-frontend, and vMix's state from vMix's API, both on this computer, to annotate the clips of vMix's Replay with the events of the Deadlock match you enter. It comes as two programs: 30rock itself, and its installer.

## What 30rock reads

30rock asks vMix's API only on this computer, and accepts no connection from the network.

## What 30rock keeps

30rock keeps its settings, among them the ID of the match you entered, a log of its last two runs, and what it wrote as it last crashed, if it did, on this computer, in your account's local application data folder.

## Diagnostics

To find and fix problems, 30rock's releases send crash reports and diagnostics (a build from the source code sends none) to Sentry (Functional Software, Inc., sentry.io), a service that stores them on our behalf, in the United States:

- **Errors and crash reports:** what went wrong and where in 30rock's code, with what it logged before, and for the installer, the names (not the folders) of the program files that were loaded. 30rock reports a crash the next time it starts. The installer reports one only if it happens while the installer is running its own code, at its next step or the next time it runs.
- **Usage statistics:**
  - Each time 30rock starts: whether it crashed the time before, whether a match is set (not which), and whether it showed its window.
  - Each install, upgrade, repair, or removal: its steps, how it ended, whether it showed its pages, and the options chosen. For each, also whether it found an x86-64 processor with AVX2, which 30rock needs, whether it found vMix (not where), what Windows audited of programs starting and exiting before setup changed it, how many copies of 30rock it asked to quit, and why it refused to install, if it did.
- **This computer:** 30rock's version, the Windows version, the processor, and the amount of memory.

Neither program sends names (yours, this computer's, or your servers'), user, account, or device IDs, network (MAC or IP) addresses, the match you entered, the names of your files, or anything else that identifies you or your organization. Our diagnostics service is set not to store IP addresses, though it notes roughly where each report came from (the city, region, and country), which it works out from the connection before discarding the address.

This is used only to diagnose and improve 30rock. It isn't sold, shared for advertising, or combined with other data. Sentry keeps it for up to 90 days.

## Turning diagnostics off

Set the environment variable `DO_NOT_TRACK` to `1` (any value but empty, `0`, or `false` will do), and a program that sees it sends nothing. Each reads its own environment:

- **30rock** reads your account's: `setx DO_NOT_TRACK 1` is enough, then quit 30rock from its tray icon's menu and start it again.
- **The installer** reads what Windows Installer runs it with: set `DO_NOT_TRACK` system-wide before installing, for instance with `setx /M DO_NOT_TRACK 1` as an administrator, and it sends nothing either.

Set system-wide, it turns off both.

## Children

30rock isn't directed at children and doesn't knowingly collect children's personal information.

## Contact

Questions: regulad@regulad.xyz.

## Changes

We'll update this page, and its effective date, if any of it changes.
