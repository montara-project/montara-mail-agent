//! `anydoc-convert pdf|docx`: the file on stdin, its Markdown on stdout.
//!
//! The files come from users, so none is trusted. The API starts one process
//! per file, with no environment and a time limit; this sets the memory limit.
//! internal/lib/anydoc reads the exit codes.

use std::alloc::System;
use std::io::{Read, Write, stdin, stdout};
use std::process::ExitCode;

use anydoc::{ConvertError, Format};
use cap::Cap;

/// The memory limit, past which the process is aborted. A CV takes about 15 MB,
/// a hostile PDF of 1.5 MB took 3 GB. It is not an rlimit: those stop the
/// emulator that builds the amd64 image on a Mac.
#[global_allocator]
static ALLOCATOR: Cap<System> = Cap::new(System, 512 << 20);

fn main() -> ExitCode {
    let format = match std::env::args().nth(1).as_deref() {
        Some("pdf") => Format::Pdf,
        Some("docx") => Format::Docx,
        _ => {
            eprintln!("usage: anydoc-convert pdf|docx < file");
            return ExitCode::from(64);
        }
    };
    let mut file = Vec::new();
    stdin().read_to_end(&mut file).expect("read the file");
    match anydoc::to_markdown_bytes(&file, format) {
        Ok(markdown) => {
            stdout().write_all(markdown.as_bytes()).expect("write the Markdown");
            ExitCode::SUCCESS
        }
        // Pages that are scans or images. anydoc offers to send those to a
        // hosted service, which a CV must not go to.
        Err(ConvertError::NeedsOcr { .. }) => ExitCode::from(3),
        Err(ConvertError::ResourceLimit { .. }) => ExitCode::from(4),
        Err(_) => ExitCode::from(2),
    }
}
