// SPDX-License-Identifier: AGPL-3.0-or-later
//! The package's own pages, for an install started by hand (silent installs
//! never show them): fe-msi-kit's standard ones in 30rock's words, as
//! srtrelay-sync-frontend's installer lays them out, from which these are
//! copied without its Clock page (AGENTS.md, "The installer").
//!
//! - License ([`crate::license`]). It asks nothing: the AGPL needn't be
//!   accepted to install or run a program.
//! - Privacy: the privacy policy, `PRIVACY.md`, as it's installed. It asks
//!   nothing either: the policy says how to turn diagnostics off.
//! - vMix, then Install: whether Windows opens 30rock when vMix starts, and
//!   closes it when vMix closes (AGENTS.md, "The installer"), each checkbox
//!   ticked, as srtrelay-sync-frontend's are, and a note that the auditing
//!   they take fills the Security log faster. Where vMix isn't installed, both
//!   are grayed out, and a note says a repair sets them up once it is.
//!   `CheckVMix` (`crates/_30rock-msi-ca`) finds vMix, before the pages, and
//!   unticks a checkbox that was unticked when 30rock was last installed or
//!   repaired.
//! - Repair or remove: vMix's two checkboxes under Repair, and "Disable
//!   auditing (not recommended)" under Remove, as srtrelay-sync-frontend's
//!   has it.
//! - Progress, then Done, Cancelled or Failed, whose Finish reports how setup
//!   ended to the diagnostics; a confirmation before cancelling; the error
//!   dialog Windows Installer reports through.
//! - Done, after an install or upgrade, has "Open 30rock", ticked, whose
//!   Finish opens it (`main.rs`). Not after a repair or a removal.

use fe_msi_kit::ui::{Ends, Step, Ui, VISIBLE};
use fe_msi_kit::{n, s};

use crate::{
    APPLY_VMIX, CANCELLED, CLOSE_WITH_VMIX, DISABLE_AUDITING, DISABLE_AUDITING_ACTION, FAILED, LAUNCH, LAUNCH_FRONTEND,
    OPEN_WITH_VMIX, PRODUCT, REMOVE_VMIX, VMIX_EXE,
};

/// The first page of an install.
pub const FIRST: &str = "LicenseDlg";

/// Where Done offers to open 30rock: after an install or upgrade.
const OFFERS_LAUNCH: &str = "NOT Installed";

/// Where vMix isn't installed, as `CheckVMix` found.
fn no_vmix() -> String {
    format!("NOT {VMIX_EXE}")
}

/// Shows `control` only while `condition` holds, starting hidden, as
/// [`Ui::shown_if`] shows a text: for a checkbox.
fn show_only_if(ui: &mut Ui, dialog: &str, control: &str, condition: &str) {
    let row = ui
        .control
        .rows
        .iter_mut()
        .find(|r| r[0].as_deref() == Some(dialog) && r[1].as_deref() == Some(control))
        .unwrap_or_else(|| panic!("{dialog} has no control {control}"));
    let attributes: i32 = row[7].as_deref().and_then(|a| a.parse().ok()).unwrap();
    row[7] = n(attributes & !VISIBLE);
    ui.condition.row(vec![s(dialog), s(control), s("Show"), s(condition)]);
    ui.condition.row(vec![s(dialog), s(control), s("Hide"), s(&format!("NOT ({condition})"))]);
}

/// The pages. `license` and `privacy` are the license and privacy pages'
/// RTF.
pub fn build(license: &str, privacy: &str) -> Ui {
    let mut ui = Ui::new(PRODUCT);

    let step = Step {
        dialog: FIRST,
        title: "License",
        description: "30rock is free software, under this license.",
        back: None,
        next: Some("PrivacyDlg"),
        before: &[],
    };
    let note = "You don't have to accept this license to install or use 30rock. It says what you may do when you \
                copy, change or share it.";
    ui.document_page(&step, "LicenseText", license, note);

    let step = Step {
        dialog: "PrivacyDlg",
        title: "Privacy",
        description: "What 30rock sends to find and fix problems, and how to turn it off.",
        back: Some(FIRST),
        next: Some("VMixDlg"),
        before: &[],
    };
    let note = "This is 30rock's privacy policy, which is installed with it. Nothing on this page changes your \
                computer.";
    ui.document_page(&step, "PrivacyText", privacy, note);

    vmix(&mut ui);
    maintenance(&mut ui);
    ui.progress_page();
    // The Cancelled and Failed pages' Finish reports how setup ended, for the
    // diagnostics (`crates/_30rock-msi-ca`), then ends it. Done's opens 30rock
    // first where it's ticked.
    let launch = format!("{LAUNCH_FRONTEND} AND {OFFERS_LAUNCH}");
    ui.ends(&Ends {
        installed: "30rock is installed. Open it from the Start menu; while it runs, its icon is in the \
                    notification area.",
        removed: "30rock is removed. Its settings and logs are left as they are.",
        finish: &[("DoAction", LAUNCH, &launch), ("EndDialog", "Return", "1")],
        cancelled: Some(CANCELLED),
        failed: Some(FAILED),
    });
    ui.check_box("ExitDlg", "Launch", (20, 126, 330, 14), LAUNCH_FRONTEND, "&Open 30rock", None);
    ui.tab_after("ExitDlg", "Finish", "Launch");
    show_only_if(&mut ui, "ExitDlg", "Launch", OFFERS_LAUNCH);
    ui.cancel_dialog();
    ui.error_dialog();

    // What the progress page says during the custom actions.
    ui.action_text
        .row(vec![s(APPLY_VMIX), s("Setting up the tasks that open and close 30rock with vMix"), None])
        .row(vec![s(REMOVE_VMIX), s("Removing the tasks that open and close 30rock with vMix"), None])
        .row(vec![s(DISABLE_AUDITING_ACTION), s("Turning off the auditing of processes"), None]);
    ui
}

/// What the auditing the vMix tasks take does to the Security log, as Parker
/// asked srtrelay-sync-frontend's page to say.
const AUDITING: &str = "Each is a scheduled task that runs as Windows logs vMix starting or exiting, so setup turns on \
     Windows' auditing of programs starting and exiting. That fills the Security log faster, so its older events \
     are overwritten sooner; the log's size isn't changed.";

/// vMix, then Install.
fn vmix(ui: &mut Ui) {
    let d = "VMixDlg";
    let step = Step {
        dialog: d,
        title: "vMix",
        description: "30rock can run whenever vMix does.",
        back: Some("PrivacyDlg"),
        next: None,
        before: &[],
    };
    ui.step(&step, "Open", "Open");
    ui.text(d, "Intro", (20, 52, 330, 26), "Windows can open 30rock when vMix starts, and close it when vMix closes.");
    ui.check_box(d, "Open", (20, 82, 330, 14), OPEN_WITH_VMIX, "&Open 30rock when vMix starts", Some("Close"));
    ui.check_box(d, "Close", (20, 98, 330, 14), CLOSE_WITH_VMIX, "&Close it when vMix closes", Some("Back"));
    for control in ["Open", "Close"] {
        ui.disabled_if(d, control, &no_vmix());
    }
    ui.text(d, "Auditing", (20, 118, 330, 40), AUDITING);
    let found = ui.italic(&format!("vMix is installed: [{VMIX_EXE}]"));
    ui.shown_if(d, "Found", (20, 164, 330, 26), &found, VMIX_EXE);
    let missing = ui.bold(
        "vMix isn't installed, so there's nothing to open 30rock with. Once it is, repair 30rock, from Settings' \
         installed apps, to set this up.",
    );
    ui.shown_if(d, "NoVMix", (20, 164, 330, 40), &missing, &no_vmix());
}

/// Repair or remove, each with its checkboxes.
fn maintenance(ui: &mut Ui) {
    let d = "MaintenanceDlg";
    // Room under Repair's text for one line: vMix's checkboxes or the line
    // saying vMix isn't installed.
    let [(x, y), (rx, ry)] = ui.maintenance_page_with_room(
        "Puts 30rock's files back as installed, with vMix's tasks as chosen below.",
        "Removes 30rock and its vMix tasks. Auditing is left alone unless ticked below.",
        20,
    );

    // vMix's two side by side, where vMix is installed, or a line saying it
    // isn't.
    ui.check_box(d, "Open", (x, y, 118, 14), OPEN_WITH_VMIX, "Open with &vMix", None);
    ui.check_box(d, "Close", (x + 122, y, 118, 14), CLOSE_WITH_VMIX, "&Close with vMix", None);
    ui.tab_after(d, "Repair", "Open");
    ui.tab_after(d, "Open", "Close");
    for control in ["Open", "Close"] {
        show_only_if(ui, d, control, VMIX_EXE);
    }
    ui.shown_if(d, "NoVMix", (x, y, 240, 14), "vMix isn't installed, so it has no tasks.", &no_vmix());

    ui.check_box(d, "Disable", (rx, ry, 240, 14), DISABLE_AUDITING, "&Disable auditing (not recommended)", None);
    ui.tab_after(d, "Remove", "Disable");
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeMap;

    use fe_msi_kit::{Cell, Table};

    use super::*;

    fn tables() -> Vec<Table> {
        build("{\\rtf1 x}", "{\\rtf1 y}").into_tables()
    }

    fn rows<'a>(tables: &'a [Table], name: &str) -> &'a [Vec<Cell>] {
        &tables.iter().find(|t| t.name == name).unwrap().rows
    }

    /// One tab cycle a dialog, controls that exist, one change of dialog a
    /// press.
    #[test]
    fn every_dialog_is_well_formed() {
        fe_msi_kit::ui::check(&tables()).unwrap();
    }

    /// Which of a dialog's controls show with the properties `values`, as
    /// Windows Installer would evaluate their conditions.
    fn shown_with(tables: &[Table], dialog: &str, values: &BTreeMap<&str, bool>) -> Vec<String> {
        let mut shown: Vec<String> = rows(tables, "ControlCondition")
            .iter()
            .filter(|r| r[0].as_deref() == Some(dialog) && r[2].as_deref() == Some("Show"))
            .filter(|r| evaluate(r[3].as_deref().unwrap(), values))
            .map(|r| r[1].clone().unwrap())
            .collect();
        shown.sort();
        shown
    }

    /// Every Hide condition is its Show condition's opposite.
    #[test]
    fn hide_is_the_opposite_of_show() {
        let tables = tables();
        let conditions = rows(&tables, "ControlCondition");
        for r in conditions.iter().filter(|r| r[2].as_deref() == Some("Show")) {
            let hide =
                conditions.iter().find(|h| h[0] == r[0] && h[1] == r[1] && h[2].as_deref() == Some("Hide")).unwrap();
            assert_eq!(hide[3], Some(format!("NOT ({})", r[3].as_deref().unwrap())));
        }
    }

    /// The vMix page's checkboxes are grayed out, with a note, where vMix
    /// isn't installed, and Repair's are hidden there, with a line in their
    /// place; both pages' set the same properties.
    #[test]
    fn the_vmix_checkboxes_need_vmix() {
        let tables = tables();
        let conditions = rows(&tables, "ControlCondition");
        for found in [true, false] {
            let values = BTreeMap::from([(VMIX_EXE, found)]);
            let page = shown_with(&tables, "VMixDlg", &values);
            assert_eq!(page, if found { ["Found"] } else { ["NoVMix"] }, "{found}");
            let repair = shown_with(&tables, "MaintenanceDlg", &values);
            let expected: &[&str] = if found { &["Close", "Open"] } else { &["NoVMix"] };
            assert_eq!(repair, expected, "{found}");
            for control in ["Open", "Close"] {
                let disable = conditions
                    .iter()
                    .find(|r| r[0] == s("VMixDlg") && r[1] == s(control) && r[2] == s("Disable"))
                    .unwrap();
                assert_eq!(evaluate(disable[3].as_deref().unwrap(), &values), !found, "{control}");
            }
        }
        let control = rows(&tables, "Control");
        for d in ["VMixDlg", "MaintenanceDlg"] {
            for (name, property) in [("Open", OPEN_WITH_VMIX), ("Close", CLOSE_WITH_VMIX)] {
                let row = control.iter().find(|r| r[0] == s(d) && r[1] == s(name)).unwrap();
                assert_eq!(row[8].as_deref(), Some(property), "{d} {name}");
            }
        }
        let disable = control.iter().find(|r| r[0] == s("MaintenanceDlg") && r[1] == s("Disable")).unwrap();
        assert_eq!(disable[8].as_deref(), Some(DISABLE_AUDITING));
    }

    /// Done's "Open 30rock" starts hidden, shows after an install or upgrade,
    /// and sets its property; Finish opens 30rock where it's ticked there,
    /// then ends setup.
    #[test]
    fn done_offers_to_open_the_frontend() {
        let tables = tables();
        let control = rows(&tables, "Control")
            .iter()
            .find(|r| r[0].as_deref() == Some("ExitDlg") && r[1].as_deref() == Some("Launch"))
            .unwrap();
        let attributes: i32 = control[7].as_deref().unwrap().parse().unwrap();
        assert_eq!(attributes & VISIBLE, 0);
        assert_eq!(control[8].as_deref(), Some(LAUNCH_FRONTEND));
        let show = rows(&tables, "ControlCondition")
            .iter()
            .find(|r| r[0].as_deref() == Some("ExitDlg") && r[1].as_deref() == Some("Launch") && r[2] == s("Show"))
            .unwrap();
        assert_eq!(show[3], s("NOT Installed"));
        let finish: Vec<_> = rows(&tables, "ControlEvent")
            .iter()
            .filter(|r| r[0].as_deref() == Some("ExitDlg") && r[1].as_deref() == Some("Finish"))
            .map(|r| (r[2].clone().unwrap(), r[3].clone().unwrap(), r[4].clone().unwrap(), r[5].clone().unwrap()))
            .collect();
        let launch = format!("{LAUNCH_FRONTEND} AND NOT Installed");
        assert_eq!(
            finish,
            [
                ("DoAction".into(), LAUNCH.into(), launch, "1".into()),
                ("EndDialog".into(), "Return".into(), "1".into(), "2".into())
            ]
        );
    }

    /// Enough of Windows Installer's condition syntax for these tests:
    /// properties, `NOT`, `AND`, `OR` and parentheses, `NOT` binding
    /// tightest and `AND` before `OR`.
    fn evaluate(condition: &str, values: &BTreeMap<&str, bool>) -> bool {
        let spaced = condition.replace('(', " ( ").replace(')', " ) ");
        let tokens: Vec<&str> = spaced.split_whitespace().collect();
        fn or(t: &[&str], i: &mut usize, v: &BTreeMap<&str, bool>) -> bool {
            let mut x = and(t, i, v);
            while t.get(*i) == Some(&"OR") {
                *i += 1;
                x |= and(t, i, v);
            }
            x
        }
        fn and(t: &[&str], i: &mut usize, v: &BTreeMap<&str, bool>) -> bool {
            let mut x = not(t, i, v);
            while t.get(*i) == Some(&"AND") {
                *i += 1;
                x &= not(t, i, v);
            }
            x
        }
        fn not(t: &[&str], i: &mut usize, v: &BTreeMap<&str, bool>) -> bool {
            *i += 1;
            match t[*i - 1] {
                "NOT" => !not(t, i, v),
                "(" => {
                    let x = or(t, i, v);
                    assert_eq!(t[*i], ")");
                    *i += 1;
                    x
                }
                name => *v.get(name).unwrap_or_else(|| panic!("no value for {name}")),
            }
        }
        let mut i = 0;
        let x = or(&tokens, &mut i, values);
        assert_eq!(i, tokens.len(), "{condition}");
        x
    }
}
