// SPDX-License-Identifier: AGPL-3.0-or-later

//! The actions themselves: what each finds, changes and reports (ChronoTV's
//! AGENTS.md, "Diagnostics"), and what every action shares ([`Action`]).
//! `lib.rs` says when Windows Installer runs each, and has their entry points.
//! QuitFrontend is `frontend.rs`'s, and the vMix actions are `vmix.rs`'s.
//!
//! None fails the install: what one can't do it says in the install's log
//! (`msiexec /l*v`) and to the diagnostics, and goes on.

use std::sync::atomic::{AtomicU32, Ordering};

use _30rock_diagnostics::{self as diagnostics, Data, Options, Status, Transaction};

use crate::install::Install;
use crate::properties::{
    AVX2_FOUND, Conditions, FACTS, INSTALLED, NEWER_FOUND, OLDER_FOUND, REMOVE, UI_LEVEL, VERSION_NT64, X64_FOUND,
    refusals,
};
use crate::report::{
    CUSTOM_ACTION, Failure, INSTALL, Outcome, action_status, ended_line, failed_text, is_x86_64, processor_line,
};
use crate::{DSN, ENVIRONMENT, RELEASE, properties, report, windows};

/// The install in whose log a panic is said: the handle of the one whose
/// action is under way, and 0 between actions.
static PANICS_IN: AtomicU32 = AtomicU32::new(0);

/// Says a panic in the log of the install whose action it happened in.
fn say_panic(text: &str) {
    let handle = PANICS_IN.load(Ordering::SeqCst);

    if handle != 0 {
        Install::new(handle).say(text);
    }
}

/// An action under way: the install it runs in, its transaction, and how
/// many things it has failed at, which make its transaction's status an
/// internal error.
///
/// Dropped, it finishes the transaction and stops the diagnostics, however
/// the action ended: Windows Installer may unload this DLL between actions,
/// so each starts and stops the diagnostics itself.
pub(crate) struct Action<'a> {
    install: &'a Install,
    transaction: Option<Transaction>,
    failures: u32,
}

impl<'a> Action<'a> {
    /// Starts the diagnostics for an action, keeping what isn't sent yet in
    /// the temporary folder of the account it runs as, and its transaction.
    /// Deferred actions read no properties, so theirs has no install context.
    pub(crate) fn begin(install: &'a Install, name: &str, operation: &str, deferred: bool) -> Self {
        // From here on, dropping it stops the diagnostics.
        let mut action = Self { install, transaction: None, failures: 0 };

        PANICS_IN.store(install.handle(), Ordering::SeqCst);
        diagnostics::report_panics(say_panic);
        if let Some(database) = windows::temp_folder().and_then(|temp| report::database(&temp)) {
            diagnostics::start(Options {
                dsn: DSN,
                release: RELEASE,
                environment: ENVIRONMENT,
                database: &database,
                log: None,
                transport: None,
            });
        }
        action.say(&format!("{name}: {}", diagnostics::state(DSN)));
        if !deferred {
            set_install_context(install);
        }
        action.transaction = Some(diagnostics::begin(name, operation));
        action
    }

    /// A line in the install's log.
    pub(crate) fn say(&self, text: &str) {
        self.install.say(text);
    }

    /// A failure: a line in the install's log, and an error in the
    /// diagnostics.
    pub(crate) fn fail(&mut self, failure: Failure<'_>) {
        let text = failure.to_string();

        self.failures += 1;
        self.say(&text);
        diagnostics::error(&text);
    }

    /// Sets `key` of the action's transaction to `value`.
    pub(crate) fn set<'d>(&mut self, key: &str, value: impl Into<Data<'d>>) {
        if let Some(transaction) = &mut self.transaction {
            transaction.set(key, value);
        }
    }

    /// Finishes the action's transaction, an internal error if it failed at
    /// something, and stops the diagnostics.
    pub(crate) fn end(mut self, status: Status) {
        if let Some(transaction) = self.transaction.take() {
            transaction.end(action_status(status, self.failures));
        }
        // Dropped here, which stops the diagnostics.
    }

    pub(crate) fn set_number(&mut self, key: &str, name: &str, value: u32) {
        if let Err(error) = windows::set_number(key, name, value) {
            self.fail(Failure::SetNumber { key, name, value, error });
        }
    }
}

impl Drop for Action<'_> {
    fn drop(&mut self) {
        // Left only where the action panicked, which is a fault of its own.
        if let Some(transaction) = self.transaction.take() {
            transaction.end(Status::InternalError);
        }
        diagnostics::stop();
        PANICS_IN.store(0, Ordering::SeqCst);
    }
}

/// What kind of install this is.
fn kind(install: &Install) -> &'static str {
    properties::kind(install.short(REMOVE).as_deref(), install.has(INSTALLED), install.has(OLDER_FOUND))
}

/// How much of its UI it shows.
fn ui(install: &Install) -> &'static str {
    properties::ui(install.short(UI_LEVEL).as_deref())
}

/// The install's kind, its UI, the options chosen and what the searches
/// found, as the `install` context, and the first two as tags: none of it
/// identifying.
fn set_install_context(install: &Install) {
    if !diagnostics::on() {
        return;
    }
    let (kind, ui) = (kind(install), ui(install));
    let mut fields = vec![("kind", Data::Text(kind)), ("ui", Data::Text(ui))];

    fields.extend(FACTS.map(|(field, property)| (field, Data::Flag(install.has(property)))));
    diagnostics::context("install", &fields);
    diagnostics::tag("install.kind", kind);
    diagnostics::tag("install.ui", ui);
}

/// Finds whether this is an x86-64 PC, and whether its processor has AVX2,
/// for the launch conditions.
pub(crate) fn check_processor(install: &Install) {
    let mut action = Action::begin(install, "CheckProcessor", CUSTOM_ACTION, false);
    let avx2 = windows::has_avx2();
    let native = match windows::native_machine() {
        Ok(native) => Some(native),
        Err(error) => {
            action.fail(Failure::NativeMachine(error));
            None
        }
    };
    let x64 = is_x86_64(native);

    action.say(&processor_line(native, avx2));
    install.set(X64_FOUND, x64);
    install.set(AVX2_FOUND, avx2);
    action.set("x64", x64);
    action.set("avx2", avx2);
    action.end(Status::Ok);
}

/// How the install ended, as a transaction named by its kind, with why it
/// refused to go on, if it did; a failure as an error too, unless it was a
/// refusal (`Outcome::status`).
pub(crate) fn ended(install: &Install, outcome: Outcome) {
    let kind = kind(install);
    let mut action = Action::begin(install, kind, INSTALL, false);
    let refused = refusals(Conditions {
        windows_64_bit: install.has(VERSION_NT64),
        newer_found: install.has(NEWER_FOUND),
        installed: install.has(INSTALLED),
        x64_found: install.has(X64_FOUND),
        avx2_found: install.has(AVX2_FOUND),
    });
    let status = outcome.status(&refused);

    action.say(&ended_line(kind, outcome, &refused));
    action.set("outcome", outcome.name());
    action.set("refused", refused.as_str());
    if status == Status::InternalError {
        diagnostics::error(&failed_text(kind, &refused));
    }
    action.end(status);
}
