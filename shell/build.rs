// The program's own file carries the icon at every size Windows asks for,
// otherwise Explorer and the taskbar draw a blur.
fn main() {
    #[cfg(windows)]
    {
        let mut res = winresource::WindowsResource::new();
        res.set_icon("../packaging/midad.ico");
        res.set("ProductName", "Midad");
        res.set("FileDescription", "Midad, the offline transcriber");
        res.set("LegalCopyright", "MIT, Bilal Meskine");
        res.compile().expect("icon resource");
    }
}
