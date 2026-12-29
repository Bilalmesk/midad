// The program's own file carries the icon at every size Windows asks for,
// otherwise Explorer and the taskbar draw a blur.
//
// It carries the version too, and that matters more than it looks: the window
// this app opens has no console, so "ask the binary what version it is" cannot
// mean reading what it prints. Windows reads this resource instead, which is
// also what Explorer and the installer show, and CI compares it with the tag.
fn main() {
    println!("cargo:rerun-if-changed=../packaging/midad.ico");
    #[cfg(windows)]
    {
        let mut res = winresource::WindowsResource::new();
        res.set_icon("../packaging/midad.ico");
        res.set("ProductName", "Midad");
        res.set("FileDescription", "Midad, the offline transcriber");
        res.set("LegalCopyright", "MIT, Bilal Meskine");
        let version = env!("CARGO_PKG_VERSION");
        res.set("ProductVersion", version);
        res.set("FileVersion", version);
        if let Some(packed) = pack_version(version) {
            res.set_version_info(winresource::VersionInfo::PRODUCTVERSION, packed);
            res.set_version_info(winresource::VersionInfo::FILEVERSION, packed);
        }
        res.compile().expect("icon and version resource");
    }
}

/// pack_version turns 0.1.6 into the four 16-bit numbers a Windows version
/// resource holds. A version CI cannot parse is a version CI already refused.
fn pack_version(text: &str) -> Option<u64> {
    let mut parts = text.split('.').map(|p| p.parse::<u64>().ok());
    let major = parts.next()??;
    let minor = parts.next()??;
    let patch = parts.next()??;
    Some((major << 48) | (minor << 32) | (patch << 16))
}
