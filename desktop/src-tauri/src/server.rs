use url::{Host, Url};

#[derive(Debug, PartialEq, Eq)]
pub struct Server {
    pub origin: String,
    pub remote_pattern: String,
}

pub fn parse(raw: &str) -> Result<Server, String> {
    let url =
        Url::parse(raw.trim()).map_err(|err| format!("{raw:?} bukan URL yang valid: {err}"))?;
    let loopback = match url.host() {
        Some(Host::Domain(domain)) => domain == "localhost",
        Some(Host::Ipv4(ip)) => ip.is_loopback(),
        Some(Host::Ipv6(_)) => return Err(format!("{raw:?}: alamat IPv6 tidak didukung")),
        None => return Err(format!("{raw:?} tidak punya host")),
    };
    match url.scheme() {
        "https" => {}
        "http" if loopback => {}
        _ => return Err(format!("{raw:?} harus https (http hanya untuk localhost)")),
    }
    if !url.username().is_empty()
        || url.password().is_some()
        || url.path() != "/"
        || url.query().is_some()
        || url.fragment().is_some()
    {
        return Err(format!(
            "{raw:?} harus berupa skema://host[:port] tanpa path"
        ));
    }
    let origin = url.origin().ascii_serialization();
    Ok(Server {
        remote_pattern: format!("{origin}/*"),
        origin,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ok(raw: &str) -> Server {
        match parse(raw) {
            Ok(server) => server,
            Err(err) => panic!("{raw} ditolak: {err}"),
        }
    }

    #[test]
    fn accepts_https_origin() {
        assert_eq!(
            ok("https://chat.kantor.example"),
            Server {
                origin: "https://chat.kantor.example".to_owned(),
                remote_pattern: "https://chat.kantor.example/*".to_owned(),
            }
        );
    }

    #[test]
    fn normalizes_case_trailing_slash_and_default_port() {
        assert_eq!(
            ok(" HTTPS://Chat.Kantor.Example:443/ ").origin,
            "https://chat.kantor.example"
        );
    }

    #[test]
    fn keeps_custom_port() {
        assert_eq!(
            ok("https://localhost:8443").remote_pattern,
            "https://localhost:8443/*"
        );
    }

    #[test]
    fn allows_http_only_on_loopback() {
        assert_eq!(ok("http://localhost:5173").origin, "http://localhost:5173");
        assert_eq!(ok("http://127.0.0.1:5173").origin, "http://127.0.0.1:5173");
        assert!(parse("http://chat.kantor.example").is_err());
        assert!(parse("http://192.168.1.10").is_err());
    }

    #[test]
    fn rejects_non_origin_urls() {
        for raw in [
            "",
            "localhost",
            "ftp://localhost",
            "file:///C:/index.html",
            "https://localhost/app",
            "https://localhost/?a=1",
            "https://localhost/#x",
            "https://user:pass@localhost",
            "https://[::1]",
        ] {
            assert!(parse(raw).is_err(), "{raw:?} seharusnya ditolak");
        }
    }
}
