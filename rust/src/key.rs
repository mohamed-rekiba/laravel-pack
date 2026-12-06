//! `APP_KEY` for a desktop app, kept in the keychain of the operating system.

use std::collections::HashMap;
use std::io::Write;
use std::path::Path;

use laravel::crypt::{Cipher, Encrypter};

/// The keychain user of the entry. The service is the app's identifier.
const KEY_USER: &str = "APP_KEY";

/// Sets `APP_KEY` when neither the process environment nor `.env` sets it.
/// It reads the key from the keychain, or makes one and stores it there.
/// Without a keychain, it appends the new key to `.env`, with mode 600.
pub(crate) fn ensure(
    dir: &Path,
    identifier: &str,
    dotenv: &HashMap<String, String>,
) -> std::io::Result<()> {
    let set = |name: &str| {
        std::env::var(name)
            .ok()
            .filter(|v| !v.is_empty())
            .or_else(|| dotenv.get(name).cloned())
    };
    if set("APP_KEY").is_some_and(|key| !key.is_empty()) {
        return Ok(());
    }

    let entry = keyring::Entry::new(identifier, KEY_USER);
    let has_keychain = match entry.as_ref().map(keyring::Entry::get_password) {
        Ok(Ok(key)) if !key.is_empty() => {
            crate::env::set("APP_KEY", key);
            return Ok(());
        }
        Ok(Ok(_) | Err(keyring::Error::NoEntry)) => true,
        _ => false,
    };

    // The key length depends on the cipher, so the new key uses the app's.
    let cipher = match set("APP_CIPHER").filter(|name| !name.is_empty()) {
        Some(name) => name.parse::<Cipher>().map_err(|_| {
            std::io::Error::other("APP_CIPHER does not name a cipher, so no APP_KEY is made")
        })?,
        None => Cipher::default(),
    };
    let key = Encrypter::generate_key(cipher);
    if has_keychain && entry.is_ok_and(|entry| entry.set_password(&key).is_ok()) {
        crate::env::set("APP_KEY", &key);
        return Ok(());
    }
    append_key(dir, &key)?;
    crate::env::set("APP_KEY", &key);
    Ok(())
}

/// Appends `APP_KEY=key` to `.env` in `dir`, which has mode 600 on Unix.
fn append_key(dir: &Path, key: &str) -> std::io::Result<()> {
    let path = dir.join(".env");
    let existing = std::fs::read(&path).unwrap_or_default();
    let mut options = std::fs::OpenOptions::new();
    options.append(true).create(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        options.mode(0o600);
    }
    let mut file = options.open(&path)?;
    let newline = if existing.is_empty() || existing.ends_with(b"\n") {
        ""
    } else {
        "\n"
    };
    writeln!(file, "{newline}APP_KEY={key}")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn append_key_adds_a_line_after_the_last_one() {
        let dir = std::env::temp_dir().join(format!("laravel-pack-key-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        std::fs::write(dir.join(".env"), "APP_NAME=Notes").unwrap();
        append_key(&dir, "base64:abc=").unwrap();
        assert_eq!(
            std::fs::read_to_string(dir.join(".env")).unwrap(),
            "APP_NAME=Notes\nAPP_KEY=base64:abc=\n"
        );
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
