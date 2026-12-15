# 30rock privacy policy

*Effective 14 December 2026. Publisher: Parker Wahle, regulad@regulad.xyz.*

30rock is a program for the computer that runs vMix. It reads when the frames going into vMix were rendered from srtrelay-sync-frontend, and vMix's state from vMix's API, both on this computer, to annotate the clips of vMix's Replay with the events of the Deadlock match you enter.

## What 30rock reads

30rock reads srtrelay-sync-frontend's named pipe and vMix's API only on this computer, and accepts no connection from the network.

## What 30rock keeps

30rock keeps its settings, among them the ID of the match you entered, a log of its last two runs, and what it wrote as it last crashed, if it did, on this computer, in your account's local application data folder.

## Diagnostics

To find and fix problems, 30rock's releases send crash reports and diagnostics (a build from the source code sends none) to Sentry (Functional Software, Inc., sentry.io), a service that stores them on our behalf, in the United States:

- **Errors and crash reports:** what went wrong and where in 30rock's code, with what it logged before. 30rock reports a crash the next time it starts.
- **Usage statistics:** each time 30rock starts, whether it crashed the time before, whether a match is set (not which), and whether it showed its window.
- **This computer:** 30rock's version, the Windows version, the processor, and the amount of memory.

30rock doesn't send names (yours, this computer's, or your servers'), user, account, or device IDs, network (MAC or IP) addresses, the match you entered, the names of your files, or anything else that identifies you or your organization. Our diagnostics service is set not to store IP addresses, though it notes roughly where each report came from (the city, region, and country), which it works out from the connection before discarding the address.

This is used only to diagnose and improve 30rock. It isn't sold, shared for advertising, or combined with other data. Sentry keeps it for up to 90 days.

## Turning diagnostics off

Set the environment variable `DO_NOT_TRACK` to `1` (any value but empty, `0`, or `false` will do) in your account's environment, and 30rock sends nothing: `setx DO_NOT_TRACK 1` is enough, then quit 30rock from its tray icon's menu and start it again.

## Children

30rock isn't directed at children and doesn't knowingly collect children's personal information.

## Contact

Questions: regulad@regulad.xyz.

## Changes

We'll update this page, and its effective date, if any of it changes.
