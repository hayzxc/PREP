#[path = "src/server.rs"]
mod server;

use std::env::{self, VarError};

const SERVER_URL_ENV: &str = "INVENTARIS_SERVER_URL";
const DEV_SERVER_URL_ENV: &str = "INVENTARIS_DEV_SERVER_URL";

fn server_url() -> Result<String, String> {
    match env::var(SERVER_URL_ENV) {
        Ok(raw) => Ok(raw),
        Err(VarError::NotPresent) if env::var("PROFILE").as_deref() == Ok("debug") => {
            env::var(DEV_SERVER_URL_ENV).map_err(|err| format!("{DEV_SERVER_URL_ENV}: {err}"))
        }
        Err(VarError::NotPresent) => Err(format!(
            "{SERVER_URL_ENV} wajib di-set lewat environment untuk build release, misalnya {SERVER_URL_ENV}=https://chat.kantor.example"
        )),
        Err(err) => Err(format!("{SERVER_URL_ENV}: {err}")),
    }
}

fn main() -> Result<(), String> {
    println!("cargo:rerun-if-env-changed={SERVER_URL_ENV}");
    println!("cargo:rerun-if-env-changed={DEV_SERVER_URL_ENV}");
    let raw = server_url()?;
    let server = server::parse(&raw).map_err(|err| format!("{SERVER_URL_ENV}: {err}"))?;
    println!("cargo:rustc-env=SERVER_ORIGIN={}", server.origin);
    println!(
        "cargo:rustc-env=SERVER_REMOTE_PATTERN={}",
        server.remote_pattern
    );
    tauri_build::build();
    Ok(())
}
