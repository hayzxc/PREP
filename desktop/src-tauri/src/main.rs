#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

// server.rs is compiled into build.rs; it is included here only so `cargo test` runs its tests.
#[cfg(test)]
mod server;

use tauri::ipc::CapabilityBuilder;
use tauri::webview::NewWindowResponse;
use tauri::{Manager, Url, WebviewUrl, WebviewWindowBuilder};

const SERVER_ORIGIN: &str = env!("SERVER_ORIGIN");
const SERVER_REMOTE_PATTERN: &str = env!("SERVER_REMOTE_PATTERN");
const MAIN_WINDOW: &str = "main";

fn same_origin(url: &Url, server: &Url) -> bool {
    url.origin() == server.origin()
}

fn server_notifications() -> CapabilityBuilder {
    CapabilityBuilder::new("server-notifications")
        .local(false)
        .remote(SERVER_REMOTE_PATTERN.to_owned())
        .window(MAIN_WINDOW)
        .permission("notification:allow-notify")
        .permission("notification:allow-request-permission")
}

fn main() -> tauri::Result<()> {
    tauri::Builder::default()
        .plugin(tauri_plugin_notification::init())
        .setup(|app| {
            let server: Url = SERVER_ORIGIN.parse()?;
            app.add_capability(server_notifications())?;
            let allowed = server.clone();
            WebviewWindowBuilder::new(app, MAIN_WINDOW, WebviewUrl::External(server))
                .title("Kantor")
                .inner_size(1280.0, 800.0)
                .min_inner_size(800.0, 560.0)
                .on_navigation(move |url| same_origin(url, &allowed))
                .on_new_window(|_, _| NewWindowResponse::Deny)
                .build()?;
            Ok(())
        })
        .run(tauri::generate_context!())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn url(raw: &str) -> Url {
        match raw.parse() {
            Ok(url) => url,
            Err(err) => panic!("{raw}: {err}"),
        }
    }

    #[test]
    fn configured_server_is_valid_origin() {
        assert_eq!(
            server::parse(SERVER_ORIGIN).map(|s| s.remote_pattern),
            Ok(SERVER_REMOTE_PATTERN.to_owned())
        );
    }

    #[test]
    fn navigation_allowed_within_server_origin() {
        let server = url("https://localhost");
        assert!(same_origin(&url("https://localhost/"), &server));
        assert!(same_origin(&url("https://localhost/chat?c=1#m"), &server));
        assert!(same_origin(
            &url("https://localhost:443/api/v1/files/x/download"),
            &server
        ));
    }

    #[test]
    fn navigation_blocked_outside_server_origin() {
        let server = url("https://localhost");
        for raw in [
            "http://localhost/",
            "https://localhost:8443/",
            "https://evil.example/",
            "https://localhost.evil.example/",
            "about:blank",
            "data:text/html,hi",
            "file:///C:/Windows/win.ini",
        ] {
            assert!(
                !same_origin(&url(raw), &server),
                "{raw} seharusnya diblokir"
            );
        }
    }
}
