// SPDX-License-Identifier: AGPL-3.0-or-later
//! Third-party notices: the licenses of the code built into what the package
//! installs that isn't 30rock's own, which it installs as
//! `THIRD-PARTY-NOTICES.txt`, as ChronoTV's does. fe-msi-kit's `notices`
//! writes them, as the package is built. Copied from srtrelay-sync-frontend's
//! builder (AGENTS.md, "The installer"), with 30rock's icon, and without its
//! clarifications of Go packages whose licenses go-licenses can't name, since
//! go-licenses 2.0.1 names every one of 30rock's.
//!
//! **The custom actions' crates** ([`CUSTOM_ACTIONS`]). The kit has
//! cargo-about read each crate's license from its own files, so
//! `cargo-about` has to be on `PATH`. `about.toml`, in the root, is its
//! configuration: the licenses the project accepts, and where a crate's
//! license is when cargo-about doesn't find it. The project's own crates
//! aren't third parties, and what only builds or tests them (bindgen, cc,
//! cmake) isn't built in. Nor are the measurement tooling's crates, which the
//! package doesn't install.
//!
//! **sentry-native** ([`LINKED`]), which the custom actions link
//! (`crates/_30rock-diagnostics`), and the code it vendors
//! that its Windows build compiles in: mpack (`sentry_mpack.c` includes
//! `vendor/mpack.c`) and jsmn (`sentry_json.c` includes `vendor/jsmn.h`).
//! Its `stb_sprintf` is compiled for Linux only, and its libunwind isn't
//! built on Windows (its `CMakeLists.txt`). Their texts are the submodule's
//! own files, so that they have one copy. Updating sentry-native means
//! reading its `CMakeLists.txt` again for what it compiles in.
//!
//! **30rock's Go modules**, as `go-licenses` (a tool of `go.mod`) reports the
//! packages built into `30rock.exe`, each with its license file in Go's module
//! cache; Go's own runtime and standard library, under `$GOROOT/LICENSE`; and
//! Font Awesome's icon, which the program's resources carry (README.md gives
//! its attribution too). Where go-licenses can't name a license, the build
//! fails, for its license to be named here, as srtrelay-sync-frontend's
//! `GO_CLARIFIED` names those of its modules.
//!
//! The C runtime linked into the custom actions is Microsoft's, which needs
//! no notice.

use std::path::Path;
use std::process::Command;

use fe_msi_kit::Result;
use fe_msi_kit::notices as kit;

/// The file's name, as installed.
pub const FILE: &str = "THIRD-PARTY-NOTICES.txt";

/// cargo-about's configuration, in the root.
const CONFIG: &str = "about.toml";

/// The custom actions' crate, their DLL.
const CUSTOM_ACTIONS: &str = "crates/_30rock-msi-ca/Cargo.toml";

/// 30rock's package, which `go build` builds into its program.
const FRONTEND_PACKAGE: &str = "./cmd/30rock";

/// 30rock's own module, which isn't a third party: its license is
/// LICENSE.md.
const OWN_MODULE: &str = "github.com/regulad/30rock";

/// Font Awesome's icon, byte for byte (`icons/main.go`), whose comment is
/// its attribution.
const ICON: &str = "cmd/30rock/icons/person-skating.svg";

const INTRO: &str = "\
30rock and its installer's custom actions are built with the following
free software: Go modules, Go itself, Font Awesome's icon, Rust crates,
each taken under the license its entry names first, and Sentry's SDK for
C, which sends the installer's diagnostics (PRIVACY.md). Each license
follows, by number, after the list. 30rock's own license is in LICENSE.md.";

/// Where a license's text is.
enum Text {
    File(&'static str),
    /// A C source file's first comment, which holds its license.
    Header(&'static str),
}

/// A component: its name, license, where it comes from, and its text,
/// under the submodule.
struct Linked {
    name: &'static str,
    license: &'static str,
    source: &'static str,
    text: Text,
}

const SUBMODULE: &str = "third_party/sentry-native";

const LINKED: [Linked; 3] = [
    Linked {
        name: "sentry-native",
        license: "MIT",
        source: "https://github.com/getsentry/sentry-native",
        text: Text::File("LICENSE"),
    },
    Linked {
        name: "MPack, in sentry-native",
        license: "MIT",
        source: "https://github.com/ludocode/mpack",
        text: Text::Header("vendor/mpack.h"),
    },
    Linked {
        name: "jsmn, in sentry-native",
        license: "MIT",
        source: "https://github.com/zserge/jsmn",
        text: Text::Header("vendor/jsmn.h"),
    },
];

/// A C file's first comment, without its `/*`, `*/` and leading ` * `.
fn header(source: &str) -> Option<String> {
    let start = source.find("/*")?;
    let end = start + source[start..].find("*/")?;
    let body = source[start + 2..end].trim_start_matches('*');
    let lines: Vec<&str> = body
        .lines()
        .map(|l| {
            let l = l.trim_start();
            l.strip_prefix("* ").or_else(|| l.strip_prefix('*')).unwrap_or(l)
        })
        .collect();
    Some(lines.join("\n"))
}

/// sentry-native and what it vendors, each with the submodule's version and
/// its text.
fn sentry_native(root: &Path) -> Result<Vec<kit::Component>> {
    let submodule = root.join(SUBMODULE);
    // From its header, not git: a shallow checkout of the submodule, as CI
    // makes, has no tags to describe it by.
    let header_file = submodule.join("include/sentry.h");
    let sentry_h = std::fs::read_to_string(&header_file)
        .map_err(|e| format!("{}: {e} (git submodule update --init)", header_file.display()))?;
    let version = sentry_h
        .lines()
        .find_map(|l| l.trim_start_matches(['#', ' ']).strip_prefix("define SENTRY_SDK_VERSION \""))
        .and_then(|rest| rest.strip_suffix('"'))
        .ok_or_else(|| format!("{}: no SENTRY_SDK_VERSION", header_file.display()))?;
    let mut components = Vec::new();
    for l in &LINKED {
        let (path, header_only) = match l.text {
            Text::File(f) => (f, false),
            Text::Header(f) => (f, true),
        };
        let raw = std::fs::read_to_string(submodule.join(path)).map_err(|e| format!("{SUBMODULE}/{path}: {e}"))?;
        let text = if header_only { header(&raw).ok_or(format!("{SUBMODULE}/{path}: no comment"))? } else { raw };
        components.push(kit::Component {
            name: l.name.to_owned(),
            version: version.to_owned(),
            license: l.license.to_owned(),
            source: l.source.to_owned(),
            text,
            text_from: Some(format!("{SUBMODULE}/{path}")),
        });
    }
    Ok(components)
}

/// Runs `go` in the root, for Windows on x64, as 30rock is built, and
/// returns what it printed.
fn go(root: &Path, args: &[&str]) -> Result<String> {
    let out = Command::new("go")
        .args(args)
        .current_dir(root)
        .env("GOOS", "windows")
        .env("GOARCH", "amd64")
        .output()
        .map_err(|e| format!("go {}: {e}", args.join(" ")))?;
    if !out.status.success() {
        return Err(format!("go {}: {}", args.join(" "), String::from_utf8_lossy(&out.stderr)).into());
    }
    Ok(String::from_utf8(out.stdout)?)
}

/// A repository's URL from go-licenses' URL of its license file, as
/// `https://github.com/Eyevinn/mp4ff/blob/v0.64.0/bits/LICENSE.md` or
/// `https://cs.opensource.google/go/x/net/+/v0.61.0:LICENSE`.
fn repository(license_url: &str) -> Option<&str> {
    let end = license_url.find("/blob/").or_else(|| license_url.find("/+/"))?;
    Some(&license_url[..end])
}

/// 30rock's Go modules, as go-licenses reports the packages built into
/// it, each with its license file; then Go, and Font Awesome's icon.
fn frontend(root: &Path) -> Result<Vec<kit::Component>> {
    let template = crate::target(root).join("msi").join("go-licenses.tpl");
    std::fs::create_dir_all(template.parent().ok_or("no folder for the template")?)?;
    std::fs::write(
        &template,
        "{{range .}}{{.Name}}\t{{.Version}}\t{{.LicenseName}}\t{{.LicensePath}}\t{{.LicenseURL}}\n{{end}}",
    )?;
    let template = template.to_str().ok_or("the template's path isn't text")?;
    let report = go(root, &["tool", "go-licenses", "report", FRONTEND_PACKAGE, "--template", template])?;
    let mut components = Vec::new();
    for line in report.lines().filter(|l| !l.is_empty()) {
        let fields: Vec<&str> = line.split('\t').collect();
        let [name, version, license, path, url] = fields[..] else {
            return Err(format!("go-licenses: {line:?} isn't a package's five fields").into());
        };
        if name == OWN_MODULE {
            continue;
        }
        if license == "Unknown" || path == "Unknown" {
            return Err(format!("go-licenses can't name {name} {version}'s license: name it in notices.rs").into());
        }
        let text = std::fs::read_to_string(path).map_err(|e| format!("{name}: {path}: {e}"))?;
        let source = repository(url).map_or_else(|| format!("https://{name}"), str::to_owned);
        components.push(kit::Component {
            name: name.to_owned(),
            version: version.to_owned(),
            license: license.to_owned(),
            source,
            text,
            text_from: None,
        });
    }
    // Go itself: its runtime and standard library are in every program.
    let goroot = go(root, &["env", "GOROOT"])?;
    let go_license = Path::new(goroot.trim()).join("LICENSE");
    components.push(kit::Component {
        name: "Go".to_owned(),
        version: go(root, &["env", "GOVERSION"])?.trim().to_owned(),
        license: "BSD-3-Clause".to_owned(),
        source: "https://go.dev".to_owned(),
        text: std::fs::read_to_string(&go_license).map_err(|e| format!("{}: {e}", go_license.display()))?,
        text_from: None,
    });

    // Font Awesome's icon: its comment, `<!--! ... -->`, is its attribution.
    let svg = std::fs::read_to_string(root.join(ICON)).map_err(|e| format!("{ICON}: {e}"))?;
    let comment = svg
        .split_once("<!--!")
        .and_then(|(_, rest)| rest.split_once("-->"))
        .map(|(comment, _)| comment.trim())
        .ok_or_else(|| format!("{ICON}: no attribution comment"))?;
    let version = comment
        .strip_prefix("Font Awesome Free ")
        .and_then(|rest| rest.split_whitespace().next())
        .ok_or_else(|| format!("{ICON}: no version in its comment"))?;
    components.push(kit::Component {
        name: "Font Awesome Free's person-skating icon".to_owned(),
        version: version.to_owned(),
        license: "CC-BY-4.0".to_owned(),
        source: "https://fontawesome.com/icons/person-skating".to_owned(),
        text: format!(
            "{comment}\n\n30rock draws this icon in colors of its own, for its program and the states of its \
             window. The license: https://creativecommons.org/licenses/by/4.0/"
        ),
        text_from: Some(ICON.to_owned()),
    });
    Ok(components)
}

/// The package's notices: the custom actions' crates, as cargo-about reads
/// their licenses, then sentry-native and what it vendors, then 30rock's Go
/// modules, Go and its icon.
pub fn generate(root: &Path) -> Result<String> {
    let mut components = sentry_native(root)?;
    components.extend(frontend(root)?);
    kit::generate(&kit::Notices {
        title: "Third-party software in 30rock",
        intro: INTRO,
        manifests: &[root.join(CUSTOM_ACTIONS)],
        config: &root.join(CONFIG),
        components: &components,
        without_files: &[],
    })
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;

    use super::*;

    /// What the notices list: each entry's first line, its name and version.
    fn listed(notices: &str) -> BTreeSet<String> {
        let lines: Vec<&str> = notices.lines().collect();
        lines.windows(2).filter(|w| w[1].starts_with("  License: ")).map(|w| w[0].to_owned()).collect()
    }

    /// The third-party crates linked into the custom actions, as `cargo
    /// tree` has them, each as its name and version, without the project's
    /// own, which `cargo tree` gives with their folders.
    fn linked_crates() -> BTreeSet<String> {
        let cargo = std::env::var_os("CARGO").unwrap_or_else(|| "cargo".into());
        let out = Command::new(cargo)
            .current_dir(crate::root())
            .args(["tree", "--locked", "-p", "_30rock-msi-ca", "--target", "x86_64-pc-windows-msvc"])
            .args(["-e", "normal", "--prefix", "none", "-f", "{p}"])
            .output()
            .unwrap();
        assert!(out.status.success(), "cargo tree: {}", String::from_utf8_lossy(&out.stderr));
        let mut crates = BTreeSet::new();
        for line in String::from_utf8(out.stdout).unwrap().lines() {
            // `name v1.2.3`, then `(<folder>)` for a crate of the
            // workspace, `(<URL>)` for one from git, `(proc-macro)`, or
            // `(*)` for one given before.
            let mut words = line.split_whitespace();
            let (Some(name), Some(version)) = (words.next(), words.next()) else { continue };
            let own = words.next().is_some_and(|w| w != "(*)" && w != "(proc-macro)" && !w.contains("://"));
            if !own {
                crates.insert(format!("{name} {}", version.trim_start_matches('v')));
            }
        }
        crates
    }

    /// Every crate linked into the custom actions has its notice, and so
    /// does sentry-native and what it vendors, every Go package of 30rock but
    /// its own, Go and the icon: nothing missing, and nothing else.
    #[test]
    fn everything_built_in_has_a_notice() {
        let root = crate::root();
        let notices = generate(&root).unwrap();
        let crates = linked_crates();
        assert!(!crates.iter().any(|c| c.starts_with("_30rock")), "{crates:?}");
        assert!(crates.iter().any(|c| c.starts_with("windows-sys ")), "{crates:?}");
        let mut expected = crates;
        expected.extend(sentry_native(&root).unwrap().iter().map(|c| format!("{} {}", c.name, c.version)));
        let frontend = frontend(&root).unwrap();
        expected.extend(frontend.iter().map(|c| format!("{} {}", c.name, c.version)));
        assert_eq!(listed(&notices), expected);
        for name in ["github.com/tailscale/walk ", "github.com/getsentry/sentry-go ", "Go go1."] {
            assert!(expected.iter().any(|c| c.starts_with(name)), "no {name}in {expected:?}");
        }
        assert!(!expected.iter().any(|c| c.starts_with(OWN_MODULE)), "{expected:?}");
    }

    /// Every component of [`LINKED`], with its copyright and permission
    /// notice, out of its file's comment; and the icon's attribution.
    #[test]
    fn every_notice_is_there() {
        let notices = generate(&crate::root()).unwrap();
        for copyright in [
            "Copyright (c) 2019 Sentry (https://sentry.io) and individual contributors.",
            "Copyright (c) 2015-2018 Nicholas Fraser",
            "Copyright (c) 2010 Serge Zaitsev",
            "Copyright 2026 Fonticons, Inc.",
        ] {
            assert!(notices.contains(copyright), "no {copyright:?}");
        }
        let permission = "The above copyright notice and this permission notice shall be included";
        for c in sentry_native(&crate::root()).unwrap() {
            assert!(c.text.contains(permission), "{}", c.name);
            assert!(c.text.is_ascii() && !c.text.contains("/*") && !c.text.contains("*/"), "{}", c.name);
            assert!(!c.text.contains("\n * ") && !c.text.starts_with(" * "), "{}", c.name);
        }
    }

    /// No text is a template nobody filled in, which would name nobody. The
    /// kit refuses one; this is the same check, on what it wrote.
    #[test]
    fn no_text_is_a_template() {
        let notices = generate(&crate::root()).unwrap();
        assert_eq!(kit::placeholder(&notices), None);
    }

    /// What's listed is what sentry-native's Windows build compiles in.
    #[test]
    fn the_vendored_code_is_what_windows_builds() {
        let src = crate::root().join(SUBMODULE).join("src");
        let read = |f: &str| std::fs::read_to_string(src.join(f)).unwrap();
        assert!(read("sentry_mpack.c").contains("#include \"../vendor/mpack.c\""));
        assert!(read("sentry_json.c").contains("#include \"../vendor/jsmn.h\""));
        // stb_sprintf is the one source file of its own, behind a condition.
        let lists = std::fs::read_to_string(crate::root().join(SUBMODULE).join("CMakeLists.txt")).unwrap();
        let before = &lists[..lists.find("vendor/stb_sprintf.c").unwrap()];
        assert!(before[before.rfind("if(").unwrap()..].starts_with("if(LINUX)"), "stb_sprintf");
    }

    #[test]
    fn a_repository_is_its_license_files_url_cut() {
        assert_eq!(
            repository("https://github.com/Eyevinn/mp4ff/blob/v0.64.0/bits\\LICENSE.md"),
            Some("https://github.com/Eyevinn/mp4ff")
        );
        assert_eq!(
            repository("https://cs.opensource.google/go/x/net/+/v0.61.0:LICENSE"),
            Some("https://cs.opensource.google/go/x/net")
        );
        assert_eq!(repository("Unknown"), None);
    }
}
