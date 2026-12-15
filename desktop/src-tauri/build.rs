#[path = "src/server.rs"]
mod server;

const SERVER_URL_ENV: &str = "INVENTARIS_SERVER_URL";

fn main() -> Result<(), String> {
    println!("cargo:rerun-if-env-changed={SERVER_URL_ENV}");
    let raw = std::env::var(SERVER_URL_ENV).map_err(|err| format!("{SERVER_URL_ENV}: {err}"))?;
    let server = server::parse(&raw).map_err(|err| format!("{SERVER_URL_ENV}: {err}"))?;
    println!("cargo:rustc-env=SERVER_ORIGIN={}", server.origin);
    println!(
        "cargo:rustc-env=SERVER_REMOTE_PATTERN={}",
        server.remote_pattern
    );
    tauri_build::build();
    Ok(())
}
