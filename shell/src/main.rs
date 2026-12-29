// Midad's window: a frameless tao window holding a wry web view, with the Go
// core as a hidden child process. The page is served from inside the binary on
// a private scheme, so there is no port, no localhost server and no browser.

// The one rule that has been stated most often about this app: no console
// window, ever, whatever started it. Without this attribute a Rust binary is a
// console program, and Windows gives it a black window next to the app window -
// from the installer, from a shortcut, or from the exe itself, because all three
// are this file. There is no second console build for the command line: the
// measurements live in the window, where they can be seen.
#![cfg_attr(windows, windows_subsystem = "windows")]

use std::fs::{File, OpenOptions};
use std::io::{BufRead, BufReader, Write};
use std::path::PathBuf;
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex, OnceLock};
use std::time::{SystemTime, UNIX_EPOCH};

use tao::dpi::LogicalSize;
use tao::event::{Event, WindowEvent};
use tao::event_loop::{ControlFlow, EventLoopBuilder, EventLoopProxy};
use tao::window::{Window, WindowBuilder};
use wry::WebViewBuilder;

const INDEX_HTML: &str = include_str!("../../web/static/index.html");
const STYLE_CSS: &str = include_str!("../../web/static/style.css");
const APP_JS: &str = include_str!("../../web/static/app.js");


/// The app's own folder: %APPDATA%\Midad on Windows, the same folder the core
/// uses for transcripts and models, so the log sits next to them.
fn data_dir() -> PathBuf {
    if let Ok(v) = std::env::var("MIDAD_DATA_DIR") {
        if !v.is_empty() {
            return PathBuf::from(v);
        }
    }
    let base = if cfg!(windows) {
        std::env::var("APPDATA")
            .map(PathBuf::from)
            .unwrap_or_else(|_| PathBuf::from(std::env::var("USERPROFILE").unwrap_or_default()).join("AppData").join("Roaming"))
    } else if cfg!(target_os = "macos") {
        PathBuf::from(std::env::var("HOME").unwrap_or_default()).join("Library").join("Application Support")
    } else {
        PathBuf::from(std::env::var("HOME").unwrap_or_default()).join(".config")
    };
    base.join("Midad")
}

fn log_path() -> PathBuf { data_dir().join("midad.log") }

static LOG: OnceLock<Mutex<Option<File>>> = OnceLock::new();

/// log_line writes one line to midad.log, capped at a megabyte: with no console
/// left, this file is the only place a failure can be read afterwards, and a log
/// that can grow without limit is a disk filling up quietly.
fn log_line(tag: &str, message: &str) {
    let cell = LOG.get_or_init(|| Mutex::new(None));
    let mut guard = match cell.lock() {
        Ok(g) => g,
        Err(_) => return,
    };
    if guard.is_none() {
        let _ = std::fs::create_dir_all(data_dir());
        let p = log_path();
        if let Ok(meta) = std::fs::metadata(&p) {
            if meta.len() > 1 << 20 {
                let _ = std::fs::rename(&p, p.with_extension("log.1"));
            }
        }
        *guard = OpenOptions::new().create(true).append(true).open(&p).ok();
    }
    if let Some(file) = guard.as_mut() {
        let _ = writeln!(file, "{} {:<5} {}", stamp(), tag, message);
    }
}

/// stamp is the local clock in the log's own shape. The standard library has no
/// date formatting and one timestamp is not worth a dependency.
fn stamp() -> String {
    let secs = SystemTime::now().duration_since(UNIX_EPOCH).map(|d| d.as_secs()).unwrap_or(0);
    let days = (secs / 86400) as i64;
    let rem = secs % 86400;
    let (y, m, d) = civil_from_days(days);
    format!("{y:04}-{m:02}-{d:02} {:02}:{:02}:{:02}", rem / 3600, (rem % 3600) / 60, rem % 60)
}

/// civil_from_days turns days since 1970 into a date (Howard Hinnant's method,
/// the usual one, exact for every date this app will ever write).
fn civil_from_days(days: i64) -> (i64, u32, u32) {
    let z = days + 719_468;
    let era = (if z >= 0 { z } else { z - 146_096 }) / 146_097;
    let doe = (z - era * 146_097) as u64;
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let y = yoe as i64 + era * 400;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let d = (doy - (153 * mp + 2) / 5 + 1) as u32;
    let m = (if mp < 10 { mp + 3 } else { mp - 9 }) as u32;
    (if m <= 2 { y + 1 } else { y }, m, d)
}

/// spawn_hidden starts a child with no console window. Every child of this app
/// goes through here: the core, and anything it starts on the user's behalf.
fn spawn_hidden(command: &mut Command) -> &mut Command {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        command.creation_flags(CREATE_NO_WINDOW);
    }
    command
}

/// open_path hands a file to whatever Windows opens it with. The log is the one
/// path this may be called with, so nothing else can be opened this way.
fn open_path(path: &std::path::Path) -> std::io::Result<()> {
    let mut command = if cfg!(windows) {
        let mut c = Command::new("rundll32");
        c.arg("url.dll,FileProtocolHandler").arg(path);
        c
    } else if cfg!(target_os = "macos") {
        let mut c = Command::new("open");
        c.arg(path);
        c
    } else {
        let mut c = Command::new("xdg-open");
        c.arg(path);
        c
    };
    spawn_hidden(&mut command).spawn().map(|_| ())
}

enum UserEvent {
    Script(String),
    Dropped(Vec<String>),
    Picked(Option<String>),
    Toast(String, bool),
}

const VERSION: &str = env!("CARGO_PKG_VERSION");

fn main() {
    // A panic with no console goes nowhere at all, so it goes to the log. This
    // is the difference between a window that vanishes and a line that says why.
    std::panic::set_hook(Box::new(|info| {
        log_line("panic", &format!("{info}"));
    }));

    // The version this build actually carries, asked of the binary rather than
    // of a file. CI reads it from the exe's version resource, which is what
    // Windows shows; this flag stays for anyone who redirects it somewhere.
    if std::env::args().any(|a| a == "--version") {
        let _ = writeln!(std::io::stdout(), "midad {VERSION}");
        return;
    }
    // There is no `--bench` here any more. It printed a number to a console,
    // and this binary no longer has one: the same measurement runs in the
    // window (Settings, "Measure this PC") and can be saved as a file from
    // there, which is where a person can actually read it.
    log_line("shell", &format!("start version={VERSION} exe={:?} data={:?}", std::env::current_exe().ok(), data_dir()));

    let event_loop = EventLoopBuilder::<UserEvent>::with_user_event().build();
    let proxy = event_loop.create_proxy();

    let window = WindowBuilder::new()
        .with_title("Midad")
        .with_decorations(false)
        .with_inner_size(LogicalSize::new(1080.0, 730.0))
        .with_min_inner_size(LogicalSize::new(860.0, 560.0))
        .build(&event_loop)
        .expect("window");

    let token = uuid::Uuid::new_v4().simple().to_string();
    let core = Arc::new(Mutex::new(Core::new(proxy.clone())));
    let webview = build_webview(&window, token.clone(), proxy.clone(), core.clone());

    // There is no store gate and no account: the app opens straight into itself
    // and makes no network call at start-up. The core starts here.
    core.lock().unwrap().start();

    event_loop.run(move |event, _, control_flow| {
        *control_flow = ControlFlow::Wait;
        match event {
            Event::WindowEvent { event, .. } => match event {
                WindowEvent::CloseRequested => {
                    core.lock().unwrap().stop();
                    *control_flow = ControlFlow::Exit;
                }
                WindowEvent::DroppedFile(path) => {
                    if let Some(p) = path.to_str() {
                        let _ = proxy.send_event(UserEvent::Dropped(vec![p.to_string()]));
                    }
                }
                _ => {}
            },
            Event::UserEvent(UserEvent::Script(script)) => {
                let _ = webview.evaluate_script(&script);
            }
            Event::UserEvent(UserEvent::Dropped(paths)) => {
                let payload = serde_json::json!({ "event": "dropped", "paths": paths });
                let _ = webview.evaluate_script(&format!("window.__midad && window.__midad({payload});"));
            }
            Event::UserEvent(UserEvent::Picked(path)) => {
                let payload = serde_json::json!({ "event": "picked", "path": path });
                let _ = webview.evaluate_script(&format!("window.__midad && window.__midad({payload});"));
            }
            Event::UserEvent(UserEvent::Toast(message, is_error)) => {
                let payload = serde_json::json!({ "event": "toast", "message": message, "error": is_error });
                let _ = webview.evaluate_script(&format!("window.__midad && window.__midad({payload});"));
            }
            _ => {}
        }
    });
}

fn build_webview(
    window: &Window,
    token: String,
    proxy: EventLoopProxy<UserEvent>,
    core: Arc<Mutex<Core>>,
) -> wry::WebView {
    let handler_token = token.clone();
    let ipc_proxy = proxy.clone();
    let ipc_core = core.clone();
    WebViewBuilder::new()
        .with_custom_protocol("midad".into(), move |_id, request| {
            let path = request.uri().path().to_string();
            let (mime, body): (&str, &[u8]) = match path.as_str() {
                "/" | "/index.html" => ("text/html; charset=utf-8", INDEX_HTML.as_bytes()),
                "/style.css" => ("text/css; charset=utf-8", STYLE_CSS.as_bytes()),
                "/app.js" => ("text/javascript; charset=utf-8", APP_JS.as_bytes()),
                _ => ("text/plain; charset=utf-8", b"not found"),
            };
            wry::http::Response::builder()
                .header("Content-Type", mime)
                .body(body.to_vec().into())
                .expect("response")
        })
        .with_initialization_script(&format!("window.__midadToken = '{token}'; window.__midadVersion = '{VERSION}';"))
        .with_url(format!("midad://localhost/index.html?t={token}"))
        .with_ipc_handler(move |request| {
            let body = request.body().to_string();
            let value: serde_json::Value = match serde_json::from_str(&body) {
                Ok(v) => v,
                Err(_) => return,
            };
            // Only our own page may speak to the core: the token comes in with
            // the page and nothing else knows it.
            if value.get("token").and_then(|v| v.as_str()) != Some(handler_token.as_str()) {
                return;
            }
            let cmd = value.get("cmd").and_then(|v| v.as_str()).unwrap_or("");
            match cmd {
                "pick-file" => {
                    let proxy = ipc_proxy.clone();
                    std::thread::spawn(move || {
                        let picked = rfd::FileDialog::new()
                            .add_filter(
                                "Video and audio",
                                &["mp4", "mkv", "mov", "webm", "avi", "mp3", "m4a", "wav", "flac", "ogg", "opus", "aac", "wma"],
                            )
                            .pick_file()
                            .and_then(|p| p.to_str().map(|s| s.to_string()));
                        let _ = proxy.send_event(UserEvent::Picked(picked));
                    });
                }
                "open-path" => {
                    if let Some(path) = value.get("path").and_then(|v| v.as_str()) {
                        let _ = ipc_proxy.send_event(UserEvent::Dropped(vec![path.to_string()]));
                    }
                }
                "open-url" => {
                    // One address, fixed here: the page may ask for the
                    // project's own home and nothing else.
                    let url = value.get("url").and_then(|v| v.as_str()).unwrap_or("");
                    if url == "https://github.com/Bilalmesk/midad" {
                        let _ = open_external(url);
                    }
                }
                "open-log" => {
                    // The one file the window may open: the log it writes.
                    if let Err(e) = open_path(&log_path()) {
                        log_line("shell", &format!("open log: {e}"));
                    }
                }
                "window" => {
                    if value.get("action").and_then(|v| v.as_str()) == Some("close") {
                        std::process::exit(0);
                    }
                }
                _ => {
                    // Everything else is the core's protocol, forwarded as-is.
                    ipc_core.lock().unwrap().send(&body);
                }
            }
        })
        .build(window)
        .expect("web view build")
}

/// Core is the hidden Go process that does the work.
struct Core {
    child: Option<Child>,
    stdin: Option<ChildStdin>,
    proxy: EventLoopProxy<UserEvent>,
    running: Arc<AtomicBool>,
}

impl Core {
    fn new(proxy: EventLoopProxy<UserEvent>) -> Self {
        Core { child: None, stdin: None, proxy, running: Arc::new(AtomicBool::new(false)) }
    }

    fn start(&mut self) {
        if self.running.swap(true, Ordering::SeqCst) {
            return;
        }
        let mut command = Command::new(core_path());
        command.stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped());
        spawn_hidden(&mut command);
        log_line("shell", &format!("core start {:?}", core_path()));
        let mut child = match command.spawn() {
            Ok(c) => c,
            Err(e) => {
                let _ = self.proxy.send_event(UserEvent::Toast(
                    format!("The transcription core could not start: {e}"),
                    true,
                ));
                self.running.store(false, Ordering::SeqCst);
                return;
            }
        };
        self.stdin = child.stdin.take();
        if let Some(stdout) = child.stdout.take() {
            let proxy = self.proxy.clone();
            std::thread::spawn(move || {
                let reader = BufReader::new(stdout);
                for line in reader.lines().map_while(Result::ok) {
                    if line.trim().is_empty() {
                        continue;
                    }
                    let _ = proxy.send_event(UserEvent::Script(format!(
                        "window.__midad && window.__midad({line});"
                    )));
                }
            });
        }
        // The core writes its own log too, but a crash or a Go panic goes to
        // stderr, and stderr used to be thrown away. With no console, this is
        // the only place that would have shown it.
        if let Some(stderr) = child.stderr.take() {
            std::thread::spawn(move || {
                for line in BufReader::new(stderr).lines().map_while(Result::ok) {
                    if !line.trim().is_empty() {
                        log_line("core!", &line);
                    }
                }
            });
        }
        self.child = Some(child);
    }

    fn send(&mut self, line: &str) {
        if self.stdin.is_none() {
            self.start();
        }
        if let Some(stdin) = self.stdin.as_mut() {
            let _ = writeln!(stdin, "{line}");
            let _ = stdin.flush();
        }
    }

    fn stop(&mut self) {
        if let Some(mut child) = self.child.take() {
            let _ = child.kill();
            let _ = child.wait();
        }
        self.stdin = None;
        self.running.store(false, Ordering::SeqCst);
    }
}

fn core_path() -> PathBuf {
    let exe = std::env::current_exe().unwrap_or_else(|_| PathBuf::from("midad-shell.exe"));
    let dir = exe.parent().map(PathBuf::from).unwrap_or_default();
    let name = if cfg!(windows) { "midad-core.exe" } else { "midad-core" };
    let beside = dir.join(name);
    if beside.exists() {
        return beside;
    }
    dir.join("core").join(name)
}

fn open_external(url: &str) -> std::io::Result<()> {
    let mut command = if cfg!(windows) {
        let mut c = Command::new("rundll32");
        c.args(["url.dll,FileProtocolHandler", url]);
        c
    } else if cfg!(target_os = "macos") {
        let mut c = Command::new("open");
        c.arg(url);
        c
    } else {
        let mut c = Command::new("xdg-open");
        c.arg(url);
        c
    };
    spawn_hidden(&mut command).spawn().map(|_| ())
}
