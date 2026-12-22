// Midad's window: a frameless tao window holding a wry web view, with the Go
// core as a hidden child process. The page is served from inside the binary on
// a private scheme, so there is no port, no localhost server and no browser.


use std::io::{BufRead, BufReader, Write};
use std::path::PathBuf;
use std::process::{Child, ChildStdin, Command, Stdio};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use tao::dpi::LogicalSize;
use tao::event::{Event, WindowEvent};
use tao::event_loop::{ControlFlow, EventLoopBuilder, EventLoopProxy};
use tao::window::{Window, WindowBuilder};
use wry::WebViewBuilder;

const INDEX_HTML: &str = include_str!("../../web/static/index.html");
const STYLE_CSS: &str = include_str!("../../web/static/style.css");
const APP_JS: &str = include_str!("../../web/static/app.js");

enum UserEvent {
    Script(String),
    Dropped(Vec<String>),
    Picked(Option<String>),
    Toast(String, bool),
}

const VERSION: &str = env!("CARGO_PKG_VERSION");

fn main() {
    // The version this build actually carries, asked of the binary rather than
    // of a file: CI compares it with the tag before a release goes out.
    if std::env::args().any(|a| a == "--version") {
        println!("midad {VERSION}");
        return;
    }
    // `--bench <file>` runs the whole path once and prints where the time went,
    // so a speed number can be produced on the machine that matters: the user's.
    let args: Vec<String> = std::env::args().collect();
    if let Some(i) = args.iter().position(|a| a == "--bench") {
        if let Some(path) = args.get(i + 1) {
            std::process::exit(run_bench_cli(path));
        }
        eprintln!("usage: midad-shell.exe --bench <file>");
        std::process::exit(2);
    }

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

/// run_bench_cli asks the core for a benchmark and prints it. The core does the
/// work; this only carries the answer to the console, because the point of the
/// flag is a number on the user's own machine, not a window.
fn run_bench_cli(path: &str) -> i32 {
    use std::io::{BufRead, BufReader, Write};
    let mut child = match Command::new(core_path())
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::inherit())
        .spawn()
    {
        Ok(c) => c,
        Err(e) => {
            eprintln!("the transcription core could not start: {e}");
            return 1;
        }
    };
    let request = serde_json::json!({ "id": 1, "cmd": "bench", "path": path, "lang": "auto", "model": "base" });
    if let Some(mut stdin) = child.stdin.take() {
        let _ = writeln!(stdin, "{request}");
        let _ = stdin.flush();
    }
    let mut code = 1;
    if let Some(stdout) = child.stdout.take() {
        for line in BufReader::new(stdout).lines().map_while(Result::ok) {
            let value: serde_json::Value = match serde_json::from_str(&line) {
                Ok(v) => v,
                Err(_) => continue,
            };
            match value.get("event").and_then(|v| v.as_str()) {
                Some("ready") => {}
                Some("result") => {
                    println!("{}", serde_json::to_string_pretty(&value["result"]).unwrap_or_default());
                    code = 0;
                }
                Some("error") => {
                    eprintln!("{}", value.get("error").and_then(|v| v.as_str()).unwrap_or("benchmark failed"));
                    code = 1;
                }
                _ => {}
            }
            if value.get("event").and_then(|v| v.as_str()) == Some("result") {
                break;
            }
        }
    }
    let _ = child.kill();
    let _ = child.wait();
    code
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
        command.stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::null());
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            command.creation_flags(CREATE_NO_WINDOW);
        }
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
    if cfg!(windows) {
        Command::new("rundll32").args(["url.dll,FileProtocolHandler", url]).spawn().map(|_| ())
    } else if cfg!(target_os = "macos") {
        Command::new("open").arg(url).spawn().map(|_| ())
    } else {
        Command::new("xdg-open").arg(url).spawn().map(|_| ())
    }
}
