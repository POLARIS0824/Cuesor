use std::{env, fs, path::Path, process::Command};

fn write_version_resource() -> std::path::PathBuf {
    let version = env::var("CARGO_PKG_VERSION").expect("cargo sets CARGO_PKG_VERSION");
    let mut parts = version
        .split('.')
        .map(|part| part.parse::<u16>().unwrap_or(0));
    let major = parts.next().unwrap_or(0);
    let minor = parts.next().unwrap_or(0);
    let patch = parts.next().unwrap_or(0);
    let path = Path::new(&env::var("OUT_DIR").expect("cargo sets OUT_DIR")).join("version.rc");
    let content = format!(
        r#"1 VERSIONINFO
FILEVERSION {major},{minor},{patch},0
PRODUCTVERSION {major},{minor},{patch},0
FILEOS 0x40004L
FILETYPE 0x1L
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904B0"
    BEGIN
      VALUE "CompanyName", "POLARIS"
      VALUE "FileDescription", "Cuesor"
      VALUE "FileVersion", "{version}"
      VALUE "InternalName", "Cuesor"
      VALUE "OriginalFilename", "Cuesor.exe"
      VALUE "ProductName", "Cuesor"
      VALUE "ProductVersion", "{version}"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x0409, 1200
  END
END
"#
    );
    fs::write(&path, content).expect("write version resource");
    path
}

fn main() {
    if std::env::var("CARGO_CFG_TARGET_ENV").as_deref() == Ok("gnu") {
        // Rust's bundled MinGW contains fewer import libraries than a complete GCC install.
        if let Ok(output) = Command::new("gcc")
            .arg("-print-file-name=libktmw32.a")
            .output()
        {
            let library = String::from_utf8_lossy(&output.stdout).trim().to_owned();
            if Path::new(&library).is_file() {
                println!(
                    "cargo:rustc-link-search=native={}",
                    Path::new(&library).parent().unwrap().display()
                );
            }
        }
    }
    println!("cargo:rerun-if-changed=assets/app.rc");
    println!("cargo:rerun-if-changed=assets/app.ico");
    // gpui-pre-platform supplies the process manifest (Common Controls v6,
    // asInvoker and PerMonitorV2). Embedding a second one breaks GNU .rsrc merging.
    embed_resource::compile("assets/app.rc", embed_resource::NONE)
        .manifest_required()
        .expect("embed desktop icon");
    // Keep the Explorer-visible version in step with the Cargo package version.
    let version_rc = write_version_resource();
    let _ = embed_resource::compile(&version_rc, embed_resource::NONE);
}
