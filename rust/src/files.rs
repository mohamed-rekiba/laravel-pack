//! Writes the embedded files, or the assets folder next to the binary, to
//! the data directory.

use std::path::{Path, PathBuf};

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

/// The env var that sets the place of an assets folder that the binary does
/// not embed.
pub(crate) const ASSETS_ENV: &str = "LARAVEL_PACK_ASSETS";

/// The place of the assets folder: `from_env`, the value of
/// `LARAVEL_PACK_ASSETS`, from the working directory, else `dir` next to
/// `binary`. In a macOS app bundle, the folder is in `Contents/Resources`.
pub(crate) fn assets_folder(
    dir: &str,
    from_env: Option<std::ffi::OsString>,
    binary: &Path,
) -> std::io::Result<PathBuf> {
    if let Some(folder) = from_env.filter(|folder| !folder.is_empty()) {
        return std::path::absolute(folder);
    }
    let binary = std::fs::canonicalize(binary).unwrap_or_else(|_| binary.to_path_buf());
    let mut bin = binary.parent().unwrap_or(Path::new(".")).to_path_buf();
    if bin.ends_with("Contents/MacOS") {
        bin.pop();
        bin.push("Resources");
    }
    Ok(bin.join(dir))
}

/// Makes `public` hold the files of `folder`, when they changed, and the Vite
/// manifest last. A `folder` that is `public` stays as it is.
pub(crate) fn use_folder(folder: &Path, public: &Path) -> std::io::Result<()> {
    let manifest = Path::new("build").join("manifest.json");
    if !folder.join(&manifest).is_file() {
        return Err(std::io::Error::other(format!(
            "the assets folder {} has no build/manifest.json: put the assets folder next to the binary, or name its place in {ASSETS_ENV}",
            folder.display()
        )));
    }
    if same_folder(folder, public) {
        return Ok(());
    }
    let mut names = Vec::new();
    list(folder, Path::new(""), &mut names)?;
    names.retain(|name| name != &manifest && name != Path::new("hot"));
    names.push(manifest);
    for name in names {
        write_if_changed(&public.join(&name), &std::fs::read(folder.join(&name))?)?;
    }
    Ok(())
}

/// Adds the path of each file under `root.join(at)` to `names`, from `root`.
fn list(root: &Path, at: &Path, names: &mut Vec<PathBuf>) -> std::io::Result<()> {
    for entry in std::fs::read_dir(root.join(at))? {
        let entry = entry?;
        let name = at.join(entry.file_name());
        if entry.file_type()?.is_dir() {
            list(root, &name, names)?;
        } else {
            names.push(name);
        }
    }
    Ok(())
}

/// Whether `a` and `b` are one folder.
fn same_folder(a: &Path, b: &Path) -> bool {
    matches!((std::fs::canonicalize(a), std::fs::canonicalize(b)), (Ok(a), Ok(b)) if a == b)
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
    crate::platform::make_private(dir)
}

#[cfg(test)]
mod tests {
    use super::*;

    /// A new empty folder for one test.
    fn scratch(name: &str) -> std::path::PathBuf {
        let dir = std::env::temp_dir().join(format!("laravel-pack-{name}-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&dir);
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    /// Writes an assets folder with a manifest and a file at `dir`.
    fn write_folder(dir: &Path) {
        std::fs::create_dir_all(dir.join("build")).unwrap();
        std::fs::write(dir.join("build/manifest.json"), b"{}").unwrap();
        std::fs::write(dir.join("favicon.ico"), b"icon").unwrap();
    }

    #[test]
    fn the_folder_is_next_to_the_binary_or_where_the_environment_says() {
        let bin = Path::new("/opt/notes/notes");
        assert_eq!(
            assets_folder("public", None, bin).unwrap(),
            Path::new("/opt/notes/public")
        );
        assert_eq!(
            assets_folder("web", None, bin).unwrap(),
            Path::new("/opt/notes/web")
        );
        assert_eq!(
            assets_folder(
                "public",
                None,
                Path::new("/Applications/Notes.app/Contents/MacOS/notes")
            )
            .unwrap(),
            Path::new("/Applications/Notes.app/Contents/Resources/public")
        );
        let named = std::env::temp_dir().join("assets");
        assert_eq!(
            assets_folder("public", Some(named.clone().into()), bin).unwrap(),
            named
        );
    }

    #[test]
    fn use_folder_copies_the_folder_into_public() {
        let root = scratch("use-folder");
        write_folder(&root.join("bin/public"));
        use_folder(&root.join("bin/public"), &root.join("data/public")).unwrap();
        assert_eq!(
            std::fs::read(root.join("data/public/favicon.ico")).unwrap(),
            b"icon"
        );
        assert_eq!(
            std::fs::read(root.join("data/public/build/manifest.json")).unwrap(),
            b"{}"
        );
        std::fs::remove_dir_all(&root).unwrap();
    }

    #[test]
    fn use_folder_leaves_a_folder_that_is_public_as_it_is() {
        let root = scratch("use-in-place");
        write_folder(&root.join("public"));
        let before = std::fs::metadata(root.join("public/favicon.ico"))
            .unwrap()
            .modified()
            .unwrap();
        use_folder(&root.join("public"), &root.join("public")).unwrap();
        let after = std::fs::metadata(root.join("public/favicon.ico"))
            .unwrap()
            .modified()
            .unwrap();
        assert_eq!(before, after);
        std::fs::remove_dir_all(&root).unwrap();
    }

    #[test]
    fn use_folder_names_a_folder_with_no_manifest() {
        let root = scratch("use-missing");
        let error = use_folder(&root.join("bin/public"), &root.join("data/public")).unwrap_err();
        let text = error.to_string();
        assert!(
            text.contains("bin/public") || text.contains("bin\\public"),
            "{text}"
        );
        assert!(text.contains("LARAVEL_PACK_ASSETS"), "{text}");
        std::fs::remove_dir_all(&root).unwrap();
    }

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
