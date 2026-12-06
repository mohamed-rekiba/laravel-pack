//! The `.env` file of the data directory, and the process environment.

use std::collections::HashMap;
use std::ffi::OsStr;
use std::path::Path;

/// The settings of `.env` in `dir`, or none when there is no file.
pub(crate) fn read(dir: &Path) -> std::io::Result<HashMap<String, String>> {
    match std::fs::read_to_string(dir.join(".env")) {
        Ok(text) => Ok(parse(&text)),
        Err(error) if error.kind() == std::io::ErrorKind::NotFound => Ok(HashMap::new()),
        Err(error) => Err(error),
    }
}

/// Reads `NAME=value` lines. It skips blank lines and comments, takes an
/// `export ` prefix, and takes off one pair of quotes around the value.
fn parse(text: &str) -> HashMap<String, String> {
    let mut settings = HashMap::new();
    for line in text.lines() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let line = line.strip_prefix("export ").unwrap_or(line);
        let Some((name, value)) = line.split_once('=') else {
            continue;
        };
        let value = value.trim();
        let value = ['"', '\'']
            .iter()
            .find_map(|quote| {
                value
                    .strip_prefix(*quote)
                    .and_then(|v| v.strip_suffix(*quote))
            })
            .unwrap_or(value);
        settings.insert(name.trim().to_owned(), value.to_owned());
    }
    settings
}

/// Sets `name` to `value` when neither the process environment nor `.env`
/// sets it.
pub(crate) fn set_default(dotenv: &HashMap<String, String>, name: &str, value: &str) {
    if std::env::var_os(name).is_none() && !dotenv.contains_key(name) {
        set(name, value);
    }
}

/// Sets an environment variable of the process.
pub(crate) fn set(name: &str, value: impl AsRef<OsStr>) {
    // SAFETY: laravel_pack::run sets the environment first in main, before
    // the app starts a thread.
    unsafe { std::env::set_var(name, value) };
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_reads_the_forms_of_a_dotenv_file() {
        let settings = parse(
            "# comment\n\nAPP_NAME=\"Notes app\"\nexport LOG_CHANNEL=daily\nAPP_KEY='base64:abc='\nBROKEN\n",
        );
        assert_eq!(
            settings.get("APP_NAME").map(String::as_str),
            Some("Notes app")
        );
        assert_eq!(
            settings.get("LOG_CHANNEL").map(String::as_str),
            Some("daily")
        );
        assert_eq!(
            settings.get("APP_KEY").map(String::as_str),
            Some("base64:abc=")
        );
        assert_eq!(settings.len(), 3);
    }

    #[test]
    fn a_dotenv_setting_wins_over_the_default() {
        let dotenv = HashMap::from([("LARAVEL_PACK_TEST_A".to_owned(), "dotenv".to_owned())]);
        set_default(&dotenv, "LARAVEL_PACK_TEST_A", "default");
        set_default(&dotenv, "LARAVEL_PACK_TEST_B", "default");
        assert_eq!(std::env::var("LARAVEL_PACK_TEST_A").ok(), None);
        assert_eq!(
            std::env::var("LARAVEL_PACK_TEST_B").ok().as_deref(),
            Some("default")
        );
    }
}
