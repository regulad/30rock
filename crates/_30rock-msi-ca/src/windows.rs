// SPDX-License-Identifier: AGPL-3.0-or-later

//! What the actions ask of Windows, and change in it: the processor, the
//! temporary folder, 30rock's quit event and processes, the registry's values
//! that the vMix actions read and write, and the audit policy. What is written
//! where, and what's said of it, is for `actions.rs`, `frontend.rs`, `vmix.rs`
//! and `report.rs`: this only does it, and says how Windows answered. Task
//! Scheduler is `scheduler.rs`'s.
//!
//! [`set_number`], [`delete_key`] and [`set_auditing`] change the computer
//! they run on, and take the rights of the deferred actions, which run as
//! SYSTEM. [`Event::set`] asks 30rock to quit. None of it is ever to run in a
//! test.

use std::ptr::{null, null_mut};

use windows_sys::Win32::Foundation::{
    CloseHandle, ERROR_FILE_NOT_FOUND, ERROR_NO_MORE_FILES, ERROR_NOT_ALL_ASSIGNED, ERROR_SUCCESS, GetLastError,
    HANDLE, INVALID_HANDLE_VALUE, LUID, MAX_PATH, WAIT_OBJECT_0, WIN32_ERROR,
};
use windows_sys::Win32::Security::Authentication::Identity::{
    AUDIT_POLICY_INFORMATION, Audit_DetailedTracking_ProcessCreation, Audit_DetailedTracking_ProcessTermination,
    AuditFree, AuditQuerySystemPolicy, AuditSetSystemPolicy,
};
use windows_sys::Win32::Security::{
    AdjustTokenPrivileges, LUID_AND_ATTRIBUTES, LookupPrivilegeValueW, SE_PRIVILEGE_ENABLED, SE_SECURITY_NAME,
    TOKEN_ADJUST_PRIVILEGES, TOKEN_PRIVILEGES,
};
use windows_sys::Win32::Storage::FileSystem::GetTempPath2W;
use windows_sys::Win32::System::Diagnostics::ToolHelp::{
    CreateToolhelp32Snapshot, PROCESSENTRY32W, Process32FirstW, Process32NextW, TH32CS_SNAPPROCESS,
};
use windows_sys::Win32::System::Registry::{
    HKEY_LOCAL_MACHINE, KEY_WOW64_64KEY, REG_DWORD, REG_VALUE_TYPE, RRF_RT_REG_DWORD, RRF_RT_REG_SZ,
    RRF_SUBKEY_WOW6432KEY, RRF_SUBKEY_WOW6464KEY, RegDeleteKeyExW, RegGetValueW, RegSetKeyValueW,
};
use windows_sys::Win32::System::RemoteDesktop::ProcessIdToSessionId;
use windows_sys::Win32::System::SystemInformation::{IMAGE_FILE_MACHINE, IMAGE_FILE_MACHINE_UNKNOWN};
use windows_sys::Win32::System::Threading::{
    EVENT_MODIFY_STATE, GetCurrentProcess, GetCurrentProcessId, IsProcessorFeaturePresent, IsWow64Process2, OpenEventW,
    OpenProcess, OpenProcessToken, PF_AVX2_INSTRUCTIONS_AVAILABLE, PROCESS_NAME_WIN32,
    PROCESS_QUERY_LIMITED_INFORMATION, PROCESS_SYNCHRONIZE, QueryFullProcessImageNameW, SetEvent, WaitForSingleObject,
};
use windows_sys::core::{BOOL, GUID};

use crate::wide;

/// Why the call this thread just made failed.
fn last_error() -> WIN32_ERROR {
    // SAFETY: it takes no arguments, and only reads what this thread's last
    // call left.
    unsafe { GetLastError() }
}

/// What a call that returns whether it succeeded says: nothing, or why it
/// failed. Nothing may run between the call and this.
fn done(succeeded: BOOL) -> Result<(), WIN32_ERROR> {
    if succeeded != 0 { Ok(()) } else { Err(last_error()) }
}

/// Whether the processor has AVX2, which 30rock is compiled for
/// (`GOAMD64=v3`, AGENTS.md, "The front end's code"). On an Arm PC it's the answer for the
/// processor that Windows' x64 emulation shows this DLL, so
/// [`native_machine`] is asked too.
pub(crate) fn has_avx2() -> bool {
    // Documented for Windows 10 2004 and later, which Windows 11 is.
    //
    // SAFETY: it takes any feature's number.
    unsafe { IsProcessorFeaturePresent(PF_AVX2_INSTRUCTIONS_AVAILABLE) != 0 }
}

/// The PC's own machine, an `IMAGE_FILE_MACHINE_*`, or why Windows wouldn't
/// say. On an Arm PC, this DLL runs under Windows' x64 emulation, which shows
/// it the processor it emulates, AVX2 included from Windows 11 24H2 on; only
/// `IsWow64Process2` reports the PC's own (Microsoft Learn, "How emulation
/// works on Arm" and "Adjust emulation settings on Arm").
pub(crate) fn native_machine() -> Result<IMAGE_FILE_MACHINE, WIN32_ERROR> {
    let (mut process, mut native) = (IMAGE_FILE_MACHINE_UNKNOWN, IMAGE_FILE_MACHINE_UNKNOWN);
    // SAFETY: it takes no arguments, and returns a pseudo-handle, which
    // isn't to be closed.
    let this = unsafe { GetCurrentProcess() };

    // SAFETY: this process's handle, and two locals of the type the function
    // writes.
    done(unsafe { IsWow64Process2(this, &mut process, &mut native) })?;
    Ok(native)
}

/// Room for the temporary folder, in UTF-16 code units: `MAX_PATH` and a
/// terminator, the most `GetTempPath2W` returns (Microsoft Learn).
const TEMP_UNITS: u32 = MAX_PATH + 1;

/// The temporary folder of the account this runs as, with its closing
/// backslash and no terminator: `C:\Windows\SystemTemp\` for SYSTEM, which
/// the deferred actions run as. `None` if Windows wouldn't give it.
pub(crate) fn temp_folder() -> Option<Vec<u16>> {
    let mut path = [0u16; TEMP_UNITS as usize];
    // SAFETY: path is writable for the code units it's said to hold.
    let length = unsafe { GetTempPath2W(TEMP_UNITS, path.as_mut_ptr()) } as usize;

    // 0 is a failure, and more than fits is the room a longer one needs.
    (length != 0 && length < path.len()).then(|| path[..length].to_vec())
}

/// Sets `name` under `HKEY_LOCAL_MACHINE\key` to `data`, of the type `kind`.
fn set_value(key: &str, name: &str, kind: REG_VALUE_TYPE, data: &[u8]) -> Result<(), WIN32_ERROR> {
    let (key, name) = (wide(key), wide(name));
    let size = u32::try_from(data.len()).unwrap_or(u32::MAX);

    // SAFETY: the key's and the value's names are terminated, and data is
    // readable for the bytes it's said to hold, or fewer.
    match unsafe { RegSetKeyValueW(HKEY_LOCAL_MACHINE, key.as_ptr(), name.as_ptr(), kind, data.as_ptr().cast(), size) }
    {
        ERROR_SUCCESS => Ok(()),
        error => Err(error),
    }
}

/// Sets `name` under `HKEY_LOCAL_MACHINE\key` to the number `value`, or says
/// why it couldn't.
pub(crate) fn set_number(key: &str, name: &str, value: u32) -> Result<(), WIN32_ERROR> {
    set_value(key, name, REG_DWORD, &value.to_ne_bytes())
}

/// Reads `name` under `HKEY_LOCAL_MACHINE\key` into `data`, of `size` bytes,
/// as `flags` say: its type and the registry's view. `size` comes back as the
/// bytes it holds, or needs where `data` is null.
///
/// # Safety
///
/// `data` is null, or writable for the bytes `size` says.
unsafe fn get_value(key: &[u16], name: &[u16], flags: u32, data: *mut u8, size: &mut u32) -> WIN32_ERROR {
    // SAFETY: the key's and the value's names are terminated, the type isn't
    // asked for, and data is the caller's to vouch for.
    unsafe { RegGetValueW(HKEY_LOCAL_MACHINE, key.as_ptr(), name.as_ptr(), flags, null_mut(), data.cast(), size) }
}

/// The string `name` under `HKEY_LOCAL_MACHINE\key` in the registry's 32-bit
/// view, where 32-bit installers write: `None` where there's no such value or
/// key, or why it couldn't be read.
pub(crate) fn text_32(key: &str, name: &str) -> Result<Option<String>, WIN32_ERROR> {
    let (key, name) = (wide(key), wide(name));
    let flags = RRF_RT_REG_SZ | RRF_SUBKEY_WOW6432KEY;
    let mut size = 0;

    // SAFETY: no data, so only its size is asked for.
    match unsafe { get_value(&key, &name, flags, null_mut(), &mut size) } {
        ERROR_SUCCESS => {}
        ERROR_FILE_NOT_FOUND => return Ok(None),
        error => return Err(error),
    }
    let mut text = vec![0u16; (size as usize).div_ceil(2)];
    let mut size = u32::try_from(text.len() * 2).unwrap_or(u32::MAX);
    // SAFETY: text is writable for the bytes size says.
    match unsafe { get_value(&key, &name, flags, text.as_mut_ptr().cast(), &mut size) } {
        ERROR_SUCCESS => {}
        ERROR_FILE_NOT_FOUND => return Ok(None),
        error => return Err(error),
    }
    // Up to its terminator, which RegGetValueW makes sure of.
    let units = text.get(..size as usize / 2).unwrap_or(&text);
    Ok(Some(String::from_utf16_lossy(units.split(|&unit| unit == 0).next().unwrap_or_default())))
}

/// The number `name` under `HKEY_LOCAL_MACHINE\key` in the registry's 64-bit
/// view, which [`set_number`] writes from this 64-bit DLL: `None` where
/// there's no such value or key, or why it couldn't be read.
pub(crate) fn number(key: &str, name: &str) -> Result<Option<u32>, WIN32_ERROR> {
    let (key, name) = (wide(key), wide(name));
    let mut value = 0u32;
    let mut size = size_of::<u32>() as u32;

    // SAFETY: value is writable for the bytes size says.
    match unsafe {
        get_value(&key, &name, RRF_RT_REG_DWORD | RRF_SUBKEY_WOW6464KEY, (&raw mut value).cast(), &mut size)
    } {
        ERROR_SUCCESS => Ok(Some(value)),
        ERROR_FILE_NOT_FOUND => Ok(None),
        error => Err(error),
    }
}

/// Deletes the key `HKEY_LOCAL_MACHINE\key`, which has no subkeys, and its
/// values, in the registry's 64-bit view: `false` where it didn't exist, or
/// why it couldn't be deleted.
pub(crate) fn delete_key(key: &str) -> Result<bool, WIN32_ERROR> {
    let key = wide(key);

    // SAFETY: the key's name is terminated.
    match unsafe { RegDeleteKeyExW(HKEY_LOCAL_MACHINE, key.as_ptr(), KEY_WOW64_64KEY, 0) } {
        ERROR_SUCCESS => Ok(true),
        ERROR_FILE_NOT_FOUND => Ok(false),
        error => Err(error),
    }
}

/// Enables `SeSecurityPrivilege` in this process's token, which reading and
/// setting the audit policy take (Microsoft Learn, "AuditQuerySystemPolicy"
/// and "AuditSetSystemPolicy"). SYSTEM, which the deferred actions run as,
/// holds it, but not enabled.
pub(crate) fn enable_security_privilege() -> Result<(), WIN32_ERROR> {
    let mut token = null_mut();
    // SAFETY: this process's pseudo-handle, which isn't to be closed, and a
    // local for the token's handle.
    done(unsafe { OpenProcessToken(GetCurrentProcess(), TOKEN_ADJUST_PRIVILEGES, &mut token) })?;
    let token = Handle(token);
    let mut luid = LUID::default();
    // SAFETY: this computer's privileges, by a terminated name, and a local
    // for its LUID.
    done(unsafe { LookupPrivilegeValueW(null(), SE_SECURITY_NAME, &mut luid) })?;
    let enabled = TOKEN_PRIVILEGES {
        PrivilegeCount: 1,
        Privileges: [LUID_AND_ATTRIBUTES { Luid: luid, Attributes: SE_PRIVILEGE_ENABLED }],
    };
    // SAFETY: the token is open with the right to adjust it, and the new
    // state says how many privileges it holds; the old one isn't asked for.
    done(unsafe { AdjustTokenPrivileges(token.0, 0, &enabled, 0, null_mut(), null_mut()) })?;
    // It succeeds without enabling a privilege the token doesn't hold, and
    // says so only here.
    match last_error() {
        ERROR_NOT_ALL_ASSIGNED => Err(ERROR_NOT_ALL_ASSIGNED),
        _ => Ok(()),
    }
}

/// Process Creation and Process Termination, the audit policy's subcategories
/// of events 4688 and 4689 (Microsoft Learn, "Advanced Audit Policy
/// Configuration").
pub(crate) const PROCESS_CREATION: GUID = Audit_DetailedTracking_ProcessCreation;
pub(crate) const PROCESS_TERMINATION: GUID = Audit_DetailedTracking_ProcessTermination;

/// What the audit policy audits of `subcategory`, as
/// `AUDIT_POLICY_INFORMATION`'s flags: 0 for nothing,
/// `POLICY_AUDIT_EVENT_SUCCESS` and `POLICY_AUDIT_EVENT_FAILURE`. Takes
/// [`enable_security_privilege`] first.
pub(crate) fn auditing(subcategory: &GUID) -> Result<u32, WIN32_ERROR> {
    let mut policy: *mut AUDIT_POLICY_INFORMATION = null_mut();

    // SAFETY: one subcategory, and a local for the buffer Windows allocates.
    if !unsafe { AuditQuerySystemPolicy(subcategory, 1, &mut policy) } {
        return Err(last_error());
    }
    // SAFETY: it succeeded, so the buffer holds one subcategory's policy.
    let flags = unsafe { (*policy).AuditingInformation };
    // SAFETY: the buffer is Windows', and nothing reads it after this.
    unsafe { AuditFree(policy.cast()) };
    Ok(flags)
}

/// Sets what the audit policy audits of `subcategory` to `flags`:
/// `POLICY_AUDIT_EVENT_SUCCESS` and `POLICY_AUDIT_EVENT_FAILURE`, or
/// `POLICY_AUDIT_EVENT_NONE` alone for nothing. Takes
/// [`enable_security_privilege`] first. It changes the computer it runs on.
pub(crate) fn set_auditing(subcategory: &GUID, flags: u32) -> Result<(), WIN32_ERROR> {
    // Its category is ignored (Microsoft Learn, "AuditSetSystemPolicy").
    let policy = AUDIT_POLICY_INFORMATION {
        AuditSubCategoryGuid: *subcategory,
        AuditingInformation: flags,
        AuditCategoryGuid: GUID::from_u128(0),
    };

    // SAFETY: one subcategory's policy, readable.
    if unsafe { AuditSetSystemPolicy(&policy, 1) } { Ok(()) } else { Err(last_error()) }
}

/// A handle of the kernel's, closed as it's dropped.
struct Handle(HANDLE);

impl Drop for Handle {
    fn drop(&mut self) {
        // SAFETY: the handle is open, since the call that made it succeeded,
        // and nothing uses it after this.
        unsafe { CloseHandle(self.0) };
    }
}

/// This process's ID.
pub(crate) fn this_process() -> u32 {
    // SAFETY: it takes no arguments.
    unsafe { GetCurrentProcessId() }
}

/// The Remote Desktop Services session that the process `id` runs in, or why
/// Windows wouldn't say: another user's, where this runs without their rights
/// (`PROCESS_QUERY_LIMITED_INFORMATION` on it, Microsoft Learn,
/// "ProcessIdToSessionId").
pub(crate) fn session_of(id: u32) -> Result<u32, WIN32_ERROR> {
    let mut session = 0;

    // SAFETY: it takes any process ID, and session is a local of the type the
    // function writes.
    done(unsafe { ProcessIdToSessionId(id, &mut session) })?;
    Ok(session)
}

/// A named event, open to be set.
pub(crate) struct Event(Handle);

/// The event named `name`, opened to be set (`EVENT_MODIFY_STATE`): `None`
/// where there's no object of that name, or why it couldn't be opened.
/// A `Local\` name is looked up in this process's session.
pub(crate) fn open_event(name: &str) -> Result<Option<Event>, WIN32_ERROR> {
    let name = wide(name);
    // SAFETY: the name is terminated, and the handle isn't to be inherited.
    let handle = unsafe { OpenEventW(EVENT_MODIFY_STATE, 0, name.as_ptr()) };

    if !handle.is_null() {
        return Ok(Some(Event(Handle(handle))));
    }
    match last_error() {
        ERROR_FILE_NOT_FOUND => Ok(None),
        error => Err(error),
    }
}

impl Event {
    /// Sets it, which wakes whatever waits on it.
    pub(crate) fn set(&self) -> Result<(), WIN32_ERROR> {
        // SAFETY: the event is open, with the right to set it.
        done(unsafe { SetEvent(self.0.0) })
    }
}

/// A process that ran as the processes were listed.
pub(crate) struct Listed {
    /// Its ID, which Windows gives another process once it has exited and
    /// nothing holds it open.
    pub(crate) id: u32,
    /// Its file's name, without its folder.
    pub(crate) image: String,
}

/// The processes that run, or why Windows wouldn't list them.
pub(crate) fn processes() -> Result<Vec<Listed>, WIN32_ERROR> {
    // SAFETY: a snapshot of every process takes no process's ID.
    let snapshot = unsafe { CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0) };
    if snapshot == INVALID_HANDLE_VALUE {
        return Err(last_error());
    }
    let snapshot = Handle(snapshot);
    let mut entry = PROCESSENTRY32W { dwSize: size_of::<PROCESSENTRY32W>() as u32, ..PROCESSENTRY32W::default() };
    let mut listed = Vec::new();

    // SAFETY: the snapshot is open, and entry says its own size.
    let mut next = done(unsafe { Process32FirstW(snapshot.0, &mut entry) });
    loop {
        match next {
            Ok(()) => {
                let name = &entry.szExeFile;
                let length = name.iter().position(|&unit| unit == 0).unwrap_or(name.len());

                listed.push(Listed { id: entry.th32ProcessID, image: String::from_utf16_lossy(&name[..length]) });
            }
            Err(ERROR_NO_MORE_FILES) => return Ok(listed),
            Err(error) => return Err(error),
        }
        // SAFETY: as for the first.
        next = done(unsafe { Process32NextW(snapshot.0, &mut entry) });
    }
}

/// Room for a process's file's path, in UTF-16 code units: the longest path
/// Windows has, and a terminator.
const IMAGE_UNITS: u32 = 32768;

/// A process, open to be waited for, and asked which file it runs.
pub(crate) struct Process(Handle);

/// The process `id`, opened to be waited for and asked which file it runs
/// (`SYNCHRONIZE | PROCESS_QUERY_LIMITED_INFORMATION`), or why it couldn't
/// be: `ERROR_INVALID_PARAMETER` where no process has that ID. While it's
/// open, its ID stays its own.
pub(crate) fn open_process(id: u32) -> Result<Process, WIN32_ERROR> {
    // SAFETY: it takes any process ID, and the handle isn't to be inherited.
    let handle = unsafe { OpenProcess(PROCESS_SYNCHRONIZE | PROCESS_QUERY_LIMITED_INFORMATION, 0, id) };

    if handle.is_null() { Err(last_error()) } else { Ok(Process(Handle(handle))) }
}

impl Process {
    /// The path of the file it runs, or why Windows wouldn't say.
    pub(crate) fn image(&self) -> Result<String, WIN32_ERROR> {
        let mut path = vec![0u16; IMAGE_UNITS as usize];
        let mut length = IMAGE_UNITS;

        // SAFETY: the process is open, with the right to ask; path is
        // writable for the code units length says it holds, and length is a
        // local, which the function sets to the code units it wrote.
        done(unsafe { QueryFullProcessImageNameW(self.0.0, PROCESS_NAME_WIN32, path.as_mut_ptr(), &mut length) })?;
        Ok(String::from_utf16_lossy(path.get(..length as usize).unwrap_or(&path)))
    }

    /// Waits up to `wait_ms` milliseconds for it to exit, and says whether it
    /// has. With 0, it only looks.
    pub(crate) fn wait(&self, wait_ms: u32) -> bool {
        // SAFETY: the process is open, with the right to wait for it.
        unsafe { WaitForSingleObject(self.0.0, wait_ms) == WAIT_OBJECT_0 }
    }
}
