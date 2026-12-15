// SPDX-License-Identifier: AGPL-3.0-or-later

//! The installer's custom actions, which Windows Installer runs from this DLL:
//! a check of the processor, quitting 30rock where it runs in the installing
//! user's session, and the tasks that open and close 30rock with vMix. They're
//! srtrelay-sync-frontend's (`crates/srtrelay-sync-frontend-msi-ca` there),
//! copied rather than shared, as Parker decided (AGENTS.md, "The installer"),
//! whose processor's check and install's ending are ChronoTV's
//! (`crates/chronotv-msi-ca` there). What changed: the names, which are
//! 30rock's, so that nothing collides with srtrelay-sync-frontend's, and
//! srtrelay-sync-frontend's clock (CheckClock, ApplyClock, ApplyServer and
//! ResetClock), which 30rock's installer has none of, as Parker decided. The
//! package's `CustomAction` table (`installer/`) names each by its entry point
//! here.
//!
//! - [`CheckProcessor`], before the launch conditions: whether this is an
//!   x86-64 PC, and whether its processor has AVX2, which 30rock is compiled
//!   for (`GOAMD64=v3`, AGENTS.md, "The front end's code"). This DLL is built
//!   without AVX2, so that it runs where 30rock can't, and setup can say so.
//! - [`QuitFrontend`], just before `InstallValidate`, at every install,
//!   repair, upgrade and removal: asks 30rock, where it runs in the installing
//!   user's session, to quit, as `30rock.exe --quit` does, and waits for it
//!   (`frontend.rs`), so that its file is free to replace or remove, and its
//!   tray icon goes with it.
//! - [`CheckVMix`], before the pages, or in the execute sequence where they
//!   don't run: whether vMix is installed, for the pages to say so and gray
//!   out its checkboxes where it isn't, and which of them ApplyVMix last left
//!   unticked (`vmix.rs`).
//! - [`ApplyVMix`], at install, repair and upgrade: the auditing and the task
//!   for each of "Open 30rock when vMix starts" and "Close it when vMix
//!   closes" that's ticked, and no task for each that isn't.
//! - [`RemoveVMix`], as 30rock is removed: both tasks, and ApplyVMix's record
//!   of them.
//! - [`DisableAuditing`], when "Disable auditing (not recommended)" is ticked
//!   as 30rock is removed: no auditing of processes starting and exiting, as
//!   Windows ships it. srtrelay-sync-frontend's vMix tasks take the same
//!   auditing, so it stops them too.
//!
//! ApplyVMix, RemoveVMix and DisableAuditing run deferred, as SYSTEM, and
//! check for themselves: they read no properties, but for ApplyVMix's
//! choices, which SetApplyVMix (`installer/`) gives it as its
//! CustomActionData. QuitFrontend runs immediately, as the installing user,
//! in their session, where 30rock's named event is. None fails the install:
//! what one can't do it says in the install's log (`msiexec /l*v`).
//!
//! None of the deferred actions has a rollback action: they're the last
//! actions before `InstallFinalize`, so only cancelling during one would roll
//! the install back around it, and its settings are then left as it made
//! them.
//!
//! Diagnostics (PRIVACY.md): every action reports to the installer's Sentry
//! project, `30rock-installer`, through `_30rock-diagnostics`, as
//! srtrelay-sync-frontend's, ChronoTV's and Warlock's custom actions do,
//! unless `DO_NOT_TRACK` is set in its own environment:
//!
//! - each action as a transaction, with what it found and did, and its
//!   failures as errors; the crashes of its own code, and its panics;
//! - the install's kind (install, upgrade, repair, uninstall), its UI, and
//!   the options chosen, which immediate actions read from its properties
//!   (deferred ones can't);
//! - how the install ended: [`Finished`] after `InstallFinalize`; [`Failed`]
//!   and [`Cancelled`] from the Failed and Cancelled pages' Finish, or,
//!   without the full UI, as the execute sequence's ending actions; and why
//!   it refused to install, if it did, from the launch conditions'
//!   properties, which makes a failure a failed precondition rather than an
//!   error.
//!
//! Windows Installer may unload this DLL between actions, so each starts and
//! stops the diagnostics itself.
//!
//! The build decides three things, by the environment `rustc` runs in:
//! `_30ROCK_RELEASE` and `_30ROCK_ENVIRONMENT`, which every event names, and
//! `_30ROCK_DSNS`, `1` where the DSN is built in, for a release or a trial. It also links the C runtime in
//! (`-C target-feature=+crt-static`) and names no processor (`target-cpu`),
//! as its `Cargo.toml` says how: 30rock is a Go program, which needs no
//! Visual C++ runtime, so a PC it's installed on may have none, and Windows
//! Installer loads this DLL on a processor without AVX2 too, where it refuses
//! the install. So nothing here may need either.
//!
//! Only `install.rs`, which calls Windows Installer, `windows.rs`, which
//! calls Windows, and `scheduler.rs`, which calls Task Scheduler, have
//! `unsafe`.

// Windows Installer's alone, so empty on any other platform.
#![cfg(windows)]

#[forbid(unsafe_code)]
mod actions;
#[forbid(unsafe_code)]
mod frontend;
mod install;
#[forbid(unsafe_code)]
mod properties;
#[forbid(unsafe_code)]
mod report;
mod scheduler;
#[forbid(unsafe_code)]
mod vmix;
mod windows;

use _30rock_diagnostics as diagnostics;
use windows_sys::Win32::Foundation::ERROR_SUCCESS;
use windows_sys::Win32::System::ApplicationInstallationAndServicing::MSIHANDLE;

use crate::install::Install;
use crate::report::Outcome;

/// The installer's Sentry project, `regulad/30rock-installer` (platform
/// native, from regulad/homelab's `tofu/sentry`), built in only for a tag's
/// build on GitHub or a trial's (`_30ROCK_DSNS`, which the installer's builder
/// gives), and empty otherwise, which sends nothing. A DSN only lets a client
/// send events, so it isn't a secret.
const DSN: &str = match option_env!("_30ROCK_DSNS") {
    // By its bytes: a constant can't compare strings yet.
    Some(built_in) if matches!(built_in.as_bytes(), b"1") => {
        "https://fc3979727e862953856a1bd74fc4db78@o4506961510596608.ingest.us.sentry.io/4512603463745536"
    }
    _ => "",
};

/// The release every event names: `30rock@<version>`, as the build gives it.
const RELEASE: &str = match option_env!("_30ROCK_RELEASE") {
    Some(release) => release,
    None => "30rock@dev",
};

/// `production` for a release's build, `development` for any other.
const ENVIRONMENT: &str = match option_env!("_30ROCK_ENVIRONMENT") {
    Some(environment) => environment,
    None => "development",
};

/// `text` in UTF-16, with a terminator.
fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain([0]).collect()
}

/// Runs `action` as an entry point into this project's code, in the install
/// that Windows Installer called it with: a crash in it is reported, then goes
/// on to Windows Installer; a panic in it is reported, and stops here
/// (`_30rock_diagnostics::guard`). Always succeeds, so that no action fails
/// the install.
fn run(install: MSIHANDLE, action: fn(&Install)) -> u32 {
    diagnostics::guard((), || action(&Install::new(install)));
    ERROR_SUCCESS
}

/// Before the launch conditions, in both sequences: sets `X64FOUND` where
/// this is an x86-64 PC, and `AVX2FOUND` where its processor has AVX2.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn CheckProcessor(install: MSIHANDLE) -> u32 {
    run(install, actions::check_processor)
}

/// Immediate, in the execute sequence just before `InstallValidate`, at every
/// install, repair, upgrade and removal, as the installing user, in their
/// session: asks 30rock that runs there to quit, and waits for it.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn QuitFrontend(install: MSIHANDLE) -> u32 {
    run(install, frontend::quit_frontend)
}

/// Before the pages, in the UI sequence, or in the execute sequence where
/// the UI sequence doesn't run: sets `VMIXEXE` where vMix is installed, and
/// unticks `OPENWITHVMIX` and `CLOSEWITHVMIX` where ApplyVMix last left them
/// unticked, or both where vMix isn't installed.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn CheckVMix(install: MSIHANDLE) -> u32 {
    run(install, vmix::check_vmix)
}

/// Deferred, as SYSTEM: the vMix tasks that are ticked, and their auditing,
/// and no task for those that aren't.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn ApplyVMix(install: MSIHANDLE) -> u32 {
    run(install, vmix::apply_vmix)
}

/// Deferred, as SYSTEM, as 30rock is removed: no vMix tasks.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn RemoveVMix(install: MSIHANDLE) -> u32 {
    run(install, vmix::remove_vmix)
}

/// Deferred, as SYSTEM, as 30rock is removed: no auditing of processes
/// starting and exiting.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn DisableAuditing(install: MSIHANDLE) -> u32 {
    run(install, vmix::disable_auditing)
}

/// After `InstallFinalize`, in the execute sequence, whatever the UI.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn Finished(install: MSIHANDLE) -> u32 {
    run(install, |install| actions::ended(install, Outcome::Finished))
}

/// The Failed page's Finish, or without the full UI the execute sequence's
/// ending action.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn Failed(install: MSIHANDLE) -> u32 {
    run(install, |install| actions::ended(install, Outcome::Failed))
}

/// The Cancelled page's Finish, or without the full UI the execute
/// sequence's ending action.
///
/// # Safety
///
/// Windows Installer calls it, with the install's handle.
#[unsafe(no_mangle)]
pub unsafe extern "system" fn Cancelled(install: MSIHANDLE) -> u32 {
    run(install, |install| actions::ended(install, Outcome::Cancelled))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_build_decides_what_is_sent_and_as_what() {
        // The DSN only where the build has it built in, as a release's does;
        // any other build sends nothing, and names itself a development one.
        assert_eq!(DSN.is_empty(), option_env!("_30ROCK_DSNS") != Some("1"));
        assert!(DSN.is_empty() || DSN.starts_with("https://"));
        assert_eq!(RELEASE, option_env!("_30ROCK_RELEASE").unwrap_or("30rock@dev"));
        assert_eq!(ENVIRONMENT, option_env!("_30ROCK_ENVIRONMENT").unwrap_or("development"));
    }
}
