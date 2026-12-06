//! Writes the embedded files to the data directory.

use std::path::Path;

/// The Vite manifest. It is written last, so a page never asks for a file
/// that is not there yet.
const MANIFEST: &str = "public/build/manifest.json";

/// Writes each file under `root`, when it changed, and the Vite manifest last.
pub(crate) fn write(root: &Path, files: &[(&str, &[u8])]) -> std::io::Result<()> {
    let (manifest, others): (Vec<_>, Vec<_>) =
        files.iter().partition(|(path, _)| *path == MANIFEST);
    for (path, data) in others.into_iter().chain(manifest) {
        write_if_changed(&root.join(path), data)?;
    }
    Ok(())
}

/// Replaces `path` with `data`, unless the file already holds it. It writes a
/// temporary file in the same folder and renames it into place, so a reader
/// never sees a partial file.
fn write_if_changed(path: &Path, data: &[u8]) -> std::io::Result<()> {
    if std::fs::read(path).is_ok_and(|have| have == data) {
        return Ok(());
    }
    let parent = path.parent().unwrap_or(Path::new("."));
    std::fs::create_dir_all(parent)?;
    let name = path.file_name().unwrap_or_default().to_string_lossy();
    let tmp = parent.join(format!(".tmp-{}-{name}", std::process::id()));
    std::fs::write(&tmp, data)?;
    std::fs::rename(&tmp, path).inspect_err(|_| {
        let _ = std::fs::remove_file(&tmp);
    })
}

/// The folders that a Laravel app writes to. A new data directory has none of
/// them, and SQLite does not make the folder of its database file.
const STORAGE_DIRS: &[&str] = &["storage/app", "storage/logs"];

/// Makes the storage folders under `root`.
pub(crate) fn create_storage(root: &Path) -> std::io::Result<()> {
    for dir in STORAGE_DIRS {
        std::fs::create_dir_all(root.join(dir))?;
    }
    Ok(())
}

/// Makes `dir` and its parents. On Unix, `dir` has mode 700, because it holds
/// `.env` and the app's data.
pub(crate) fn create_private_dir(dir: &Path) -> std::io::Result<()> {
    std::fs::create_dir_all(dir)?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        std::fs::set_permissions(dir, std::fs::Permissions::from_mode(0o700))?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn write_writes_each_file_and_keeps_one_that_did_not_change() {
        let root = std::env::temp_dir().join(format!("laravel-pack-files-{}", std::process::id()));
        let files: &[(&str, &[u8])] = &[(MANIFEST, b"{}"), ("public/build/app.js", b"js")];
        write(&root, files).unwrap();
        assert_eq!(
            std::fs::read(root.join("public/build/app.js")).unwrap(),
            b"js"
        );

        let before = std::fs::metadata(root.join(MANIFEST))
            .unwrap()
            .modified()
            .unwrap();
        write(&root, files).unwrap();
        let after = std::fs::metadata(root.join(MANIFEST))
            .unwrap()
            .modified()
            .unwrap();
        assert_eq!(before, after);
        std::fs::remove_dir_all(&root).unwrap();
    }
}
