use crate::proto;
use anyhow::{bail, Context, Result};
use native_tls::{Protocol, TlsConnector, TlsStream};
use std::collections::HashMap;
use std::io::{self, ErrorKind, Read};
use std::net::{TcpStream, ToSocketAddrs};
use std::os::unix::net::UnixStream;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::mpsc::{self, Receiver, Sender, TryRecvError};
use std::sync::{Arc, Mutex};
use std::thread::{self, JoinHandle};
use std::time::{Duration, Instant};

const REQUEST_TIMEOUT: Duration = Duration::from_secs(30);
const TLS_CONNECT_TIMEOUT: Duration = Duration::from_secs(10);
const TLS_IO_ACTIVE_TIMEOUT: Duration = Duration::from_millis(15);
const TLS_IO_IDLE_TIMEOUT: Duration = Duration::from_millis(100);

enum WriteHandle {
    Unix(Arc<Mutex<UnixStream>>),
    Tls {
        tx: Sender<Vec<u8>>,
        stop: Arc<AtomicBool>,
    },
}

pub struct Client {
    writer: WriteHandle,
    io_handle: Option<JoinHandle<()>>,
    pending: Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    #[allow(dead_code)]
    notif_tx: Sender<NotificationEnvelope>,
    pub notif_rx: Receiver<NotificationEnvelope>,
    #[allow(dead_code)]
    pub actor: proto::Actor,
    #[allow(dead_code)]
    pub protocol_version: i32,
    #[allow(dead_code)]
    pub server_info: proto::ServerInfo,
}

pub(crate) struct ResponseEnvelope {
    pub(crate) response: proto::Response,
}

#[derive(Debug, Clone)]
pub struct NotificationEnvelope {
    #[allow(dead_code)]
    pub raw: Vec<u8>,
    pub notification: proto::Notification,
}

#[derive(Debug, Clone)]
pub struct ClientError {
    pub code: i32,
    pub message: String,
    pub data: Option<serde_json::Value>,
}

impl std::fmt::Display for ClientError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "client error {}: {}", self.code, self.message)
    }
}

impl std::error::Error for ClientError {}

/// Parse a `BEART_REMOTE` URL such as `tls://raspberrypi.tailca43fa.ts.net:8443`
/// into `(host_port, tls_server_name)`.
pub fn parse_remote_url(raw: &str) -> Result<(String, String)> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        bail!("empty remote URL");
    }
    let rest = trimmed
        .strip_prefix("tls://")
        .ok_or_else(|| anyhow::anyhow!("unsupported remote scheme in {trimmed:?} (want tls://)"))?;
    // Strip any trailing slash/path if present.
    let authority = rest.split('/').next().unwrap_or("").trim();
    if authority.is_empty() {
        bail!("remote URL missing host: {trimmed}");
    }
    let (host, port) = if let Some(after_bracket) = authority.strip_prefix('[') {
        let (ip, remainder) = after_bracket
            .split_once(']')
            .ok_or_else(|| anyhow::anyhow!("invalid IPv6 host in remote URL: {trimmed}"))?;
        let port = remainder
            .strip_prefix(':')
            .filter(|p| !p.is_empty())
            .ok_or_else(|| anyhow::anyhow!("remote URL missing port: {trimmed}"))?;
        (ip.to_string(), port.to_string())
    } else {
        let (h, p) = authority
            .rsplit_once(':')
            .ok_or_else(|| anyhow::anyhow!("remote URL missing port: {trimmed}"))?;
        if h.is_empty() || p.is_empty() {
            bail!("remote URL missing host or port: {trimmed}");
        }
        (h.to_string(), p.to_string())
    };
    let _port_num: u16 = port
        .parse()
        .with_context(|| format!("invalid port {port:?} in remote URL: {trimmed}"))?;
    let host_port = if host.contains(':') {
        format!("[{host}]:{port}")
    } else {
        format!("{host}:{port}")
    };
    Ok((host_port, host))
}

pub fn connect(target: &str, token: &str) -> Result<Client> {
    if target.contains("://") {
        connect_tls(target, token)
    } else {
        connect_unix(target, token)
    }
}

fn connect_unix(socket_path: &str, token: &str) -> Result<Client> {
    let stream =
        UnixStream::connect(socket_path).with_context(|| format!("connect to {}", socket_path))?;
    stream.set_read_timeout(Some(Duration::from_secs(300)))?;
    let reader = stream.try_clone().context("clone stream for reader")?;
    let write_stream = Arc::new(Mutex::new(stream));

    let pending: Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>> =
        Arc::new(Mutex::new(HashMap::new()));
    let (notif_tx, notif_rx) = mpsc::channel();

    let pending_clone = pending.clone();
    let notif_tx_clone = notif_tx.clone();
    let io_handle = thread::spawn(move || {
        read_loop_unix(reader, &pending_clone, &notif_tx_clone);
    });

    let writer = WriteHandle::Unix(write_stream);
    let (actor, protocol_version, server_info) = handshake(&writer, &pending, token)?;

    Ok(Client {
        writer,
        io_handle: Some(io_handle),
        pending,
        notif_tx,
        notif_rx,
        actor,
        protocol_version,
        server_info,
    })
}

fn connect_tls(remote_url: &str, token: &str) -> Result<Client> {
    let (host_port, server_name) = parse_remote_url(remote_url)?;
    let addr = host_port
        .to_socket_addrs()
        .with_context(|| format!("resolve {host_port}"))?
        .next()
        .ok_or_else(|| anyhow::anyhow!("no addresses resolved for {host_port}"))?;

    let tcp = TcpStream::connect_timeout(&addr, TLS_CONNECT_TIMEOUT)
        .with_context(|| format!("tcp connect to {host_port}"))?;
    tcp.set_nodelay(true).ok();
    tcp.set_read_timeout(Some(Duration::from_secs(30)))
        .context("set handshake read timeout")?;
    tcp.set_write_timeout(Some(Duration::from_secs(30)))
        .context("set handshake write timeout")?;

    let connector = TlsConnector::builder()
        .min_protocol_version(Some(Protocol::Tlsv12))
        .build()
        .context("build TLS connector")?;
    let mut tls_stream = connector
        .connect(&server_name, tcp)
        .with_context(|| format!("TLS handshake with {server_name}"))?;

    tls_stream
        .get_mut()
        .set_read_timeout(Some(TLS_IO_ACTIVE_TIMEOUT))
        .context("set TLS poll read timeout")?;

    let pending: Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>> =
        Arc::new(Mutex::new(HashMap::new()));
    let (notif_tx, notif_rx) = mpsc::channel();
    let (write_tx, write_rx) = mpsc::channel::<Vec<u8>>();
    let stop = Arc::new(AtomicBool::new(false));

    let pending_clone = pending.clone();
    let notif_tx_clone = notif_tx.clone();
    let stop_clone = stop.clone();
    let io_handle = thread::spawn(move || {
        tls_io_loop(
            tls_stream,
            write_rx,
            &pending_clone,
            &notif_tx_clone,
            &stop_clone,
        );
    });

    let writer = WriteHandle::Tls { tx: write_tx, stop };
    let (actor, protocol_version, server_info) = handshake(&writer, &pending, token)?;

    Ok(Client {
        writer,
        io_handle: Some(io_handle),
        pending,
        notif_tx,
        notif_rx,
        actor,
        protocol_version,
        server_info,
    })
}

fn send_raw_frame(writer: &WriteHandle, raw: &[u8]) -> Result<()> {
    match writer {
        WriteHandle::Unix(stream_arc) => {
            let mut stream = stream_arc.lock().unwrap();
            proto::write_frame(&mut *stream, raw).context("write request frame")
        }
        WriteHandle::Tls { tx, .. } => tx
            .send(raw.to_vec())
            .map_err(|_| anyhow::anyhow!("connection closed")),
    }
}

fn handshake(
    writer: &WriteHandle,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    token: &str,
) -> Result<(proto::Actor, i32, proto::ServerInfo)> {
    let params = proto::SessionHelloParams {
        protocol_version: proto::DEFAULT_PROTOCOL_VERSION,
        client: proto::ClientInfo {
            name: "beart-tui".into(),
            version: "0.1.0".into(),
        },
        token: token.to_string(),
    };

    let (tx, rx) = mpsc::channel();
    let req_id = "1";
    {
        let mut p = pending.lock().unwrap();
        p.insert(req_id.to_string(), tx);
    }

    let params_value = serde_json::to_value(&params)?;
    let req = proto::Request {
        jsonrpc: "2.0".into(),
        method: proto::METHOD_SESSION_HELLO.into(),
        params: Some(params_value),
        id: Some(serde_json::json!(1)),
    };

    let req_raw = serde_json::to_vec(&req).context("serialize hello request")?;
    send_raw_frame(writer, &req_raw).context("write hello frame")?;

    let response = rx
        .recv_timeout(REQUEST_TIMEOUT)
        .context("timeout waiting for hello response")?
        .response;

    {
        let mut p = pending.lock().unwrap();
        p.remove(req_id);
    }

    if let Some(err) = response.error {
        bail!(ClientError {
            code: err.code,
            message: err.message,
            data: err.data,
        });
    }

    let result: proto::SessionReadyResult = response
        .result
        .map(serde_json::from_value)
        .transpose()
        .context("missing hello result")?
        .unwrap();

    Ok((result.actor, result.protocol_version, result.server))
}

fn log_rpc(method: &str, started: Instant, result: &Result<proto::Response>) {
    let ms = started.elapsed().as_millis();
    match result {
        Ok(resp) if resp.error.is_some() => {
            let err = resp.error.as_ref().unwrap();
            crate::log::warn(format!(
                "rpc {method} business_error code={} duration={ms}ms msg={}",
                err.code, err.message
            ));
        }
        Ok(_) => crate::log::info(format!("rpc {method} ok duration={ms}ms")),
        Err(e) => crate::log::error(format!("rpc {method} failed duration={ms}ms err={e}")),
    }
}

fn call_method(
    writer: &WriteHandle,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    method: &str,
    params: Option<serde_json::Value>,
) -> Result<proto::Response> {
    let id_val = {
        static NEXT_ID: AtomicU64 = AtomicU64::new(1);
        NEXT_ID.fetch_add(1, Ordering::SeqCst)
    };
    let id_str = id_val.to_string();
    let id_json = serde_json::json!(id_val);

    let (tx, rx) = mpsc::channel();
    {
        let mut p = pending.lock().unwrap();
        p.insert(id_str.clone(), tx);
    }

    let req = proto::Request {
        jsonrpc: "2.0".into(),
        method: method.into(),
        params,
        id: Some(id_json),
    };

    let req_raw = serde_json::to_vec(&req).context("serialize request")?;
    if let Err(e) = send_raw_frame(writer, &req_raw) {
        let mut p = pending.lock().unwrap();
        p.remove(&id_str);
        return Err(e);
    }

    let started = Instant::now();
    let result = match rx.recv_timeout(REQUEST_TIMEOUT) {
        Ok(envelope) => {
            let mut p = pending.lock().unwrap();
            p.remove(&id_str);
            Ok(envelope.response)
        }
        Err(mpsc::RecvTimeoutError::Timeout) => {
            let mut p = pending.lock().unwrap();
            p.remove(&id_str);
            bail!(ClientError {
                code: -32000,
                message: "request timeout".into(),
                data: None,
            })
        }
        Err(mpsc::RecvTimeoutError::Disconnected) => {
            bail!(ClientError {
                code: -32000,
                message: "connection closed".into(),
                data: None,
            })
        }
    };
    log_rpc(method, started, &result);
    result
}

fn dispatch_frame(
    raw: Vec<u8>,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    notif_tx: &Sender<NotificationEnvelope>,
) {
    if raw.is_empty() {
        return;
    }

    let id_present = {
        #[derive(serde::Deserialize)]
        struct IdCheck {
            #[serde(default)]
            id: Option<serde_json::Value>,
        }
        match serde_json::from_slice::<IdCheck>(&raw) {
            Ok(check) => check.id.is_some(),
            Err(_) => return,
        }
    };

    if id_present {
        if let Ok(resp) = serde_json::from_slice::<proto::Response>(&raw) {
            let id_str = resp.id.as_ref().map(|v| v.to_string()).unwrap_or_default();
            let mut p = pending.lock().unwrap();
            if let Some(tx) = p.remove(&id_str) {
                let _ = tx.send(ResponseEnvelope { response: resp });
            }
        }
    } else if let Ok(notif) = serde_json::from_slice::<proto::Notification>(&raw) {
        let env = NotificationEnvelope {
            raw,
            notification: notif,
        };
        let _ = notif_tx.send(env);
    }
}

fn notify_closed(
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    notif_tx: &Sender<NotificationEnvelope>,
) {
    // Wake every waiting caller immediately instead of letting each hang for REQUEST_TIMEOUT.
    if let Ok(mut p) = pending.lock() {
        p.clear();
    }
    let _ = notif_tx.send(NotificationEnvelope {
        raw: Vec::new(),
        notification: proto::Notification {
            jsonrpc: "2.0".into(),
            method: "connection.closed".into(),
            params: None,
        },
    });
}

/// Stateful length-prefixed frame reader that preserves partial reads across
/// `WouldBlock`/`TimedOut` errors so fragmented responses are never corrupted.
struct FrameReader {
    len_buf: [u8; 4],
    len_pos: usize,
    body_buf: Vec<u8>,
    body_pos: usize,
}

impl FrameReader {
    fn new() -> Self {
        Self {
            len_buf: [0u8; 4],
            len_pos: 0,
            body_buf: Vec::new(),
            body_pos: 0,
        }
    }

    fn try_read_frame<R: Read>(&mut self, reader: &mut R) -> io::Result<Option<Vec<u8>>> {
        while self.len_pos < 4 {
            match reader.read(&mut self.len_buf[self.len_pos..]) {
                Ok(0) => {
                    return Err(io::Error::new(
                        ErrorKind::UnexpectedEof,
                        "connection closed while reading frame header",
                    ));
                }
                Ok(n) => self.len_pos += n,
                Err(e) if matches!(e.kind(), ErrorKind::WouldBlock | ErrorKind::TimedOut) => {
                    return Ok(None);
                }
                Err(e) if e.kind() == ErrorKind::Interrupted => continue,
                Err(e) => return Err(e),
            }
        }

        if self.body_buf.is_empty() {
            let length = u32::from_be_bytes(self.len_buf);
            if length > proto::MAX_FRAME_SIZE {
                return Err(io::Error::new(
                    ErrorKind::InvalidData,
                    format!("frame too large: {length} bytes"),
                ));
            }
            if length == 0 {
                self.len_pos = 0;
                return Ok(Some(Vec::new()));
            }
            self.body_buf = vec![0u8; length as usize];
            self.body_pos = 0;
        }

        while self.body_pos < self.body_buf.len() {
            match reader.read(&mut self.body_buf[self.body_pos..]) {
                Ok(0) => {
                    return Err(io::Error::new(
                        ErrorKind::UnexpectedEof,
                        "connection closed while reading frame body",
                    ));
                }
                Ok(n) => self.body_pos += n,
                Err(e) if matches!(e.kind(), ErrorKind::WouldBlock | ErrorKind::TimedOut) => {
                    return Ok(None);
                }
                Err(e) if e.kind() == ErrorKind::Interrupted => continue,
                Err(e) => return Err(e),
            }
        }

        let frame = std::mem::take(&mut self.body_buf);
        self.len_pos = 0;
        self.body_pos = 0;
        Ok(Some(frame))
    }
}

fn read_loop_unix(
    mut stream: UnixStream,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    notif_tx: &Sender<NotificationEnvelope>,
) {
    loop {
        match proto::read_frame(&mut stream) {
            Ok(data) => dispatch_frame(data, pending, notif_tx),
            Err(_) => {
                notify_closed(pending, notif_tx);
                return;
            }
        }
    }
}

fn tls_io_loop(
    mut stream: TlsStream<TcpStream>,
    write_rx: Receiver<Vec<u8>>,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    notif_tx: &Sender<NotificationEnvelope>,
    stop: &Arc<AtomicBool>,
) {
    let mut frame_reader = FrameReader::new();
    let mut current_timeout = TLS_IO_ACTIVE_TIMEOUT;

    loop {
        if stop.load(Ordering::Relaxed) {
            return;
        }

        loop {
            match write_rx.try_recv() {
                Ok(raw) => {
                    if proto::write_frame(&mut stream, &raw).is_err() {
                        notify_closed(pending, notif_tx);
                        return;
                    }
                }
                Err(TryRecvError::Empty) => break,
                Err(TryRecvError::Disconnected) => return,
            }
        }

        let has_pending = pending.lock().map(|p| !p.is_empty()).unwrap_or(false);
        let desired_timeout = if has_pending {
            TLS_IO_ACTIVE_TIMEOUT
        } else {
            TLS_IO_IDLE_TIMEOUT
        };
        if desired_timeout != current_timeout {
            let _ = stream.get_mut().set_read_timeout(Some(desired_timeout));
            current_timeout = desired_timeout;
        }

        match frame_reader.try_read_frame(&mut stream) {
            Ok(Some(data)) => dispatch_frame(data, pending, notif_tx),
            Ok(None) => continue,
            Err(_) => {
                notify_closed(pending, notif_tx);
                return;
            }
        }
    }
}

impl Client {
    pub fn call(&self, method: &str, params: Option<serde_json::Value>) -> Result<proto::Response> {
        call_method(&self.writer, &self.pending, method, params)
    }

    pub fn call_typed<T: serde::de::DeserializeOwned>(
        &self,
        method: &str,
        params: Option<serde_json::Value>,
    ) -> Result<T> {
        let response = self.call(method, params)?;
        if let Some(err) = response.error {
            bail!(ClientError {
                code: err.code,
                message: err.message,
                data: err.data,
            });
        }
        let value = response.result.context("missing result in response")?;
        Ok(serde_json::from_value(value)?)
    }

    pub fn subscribe(
        &self,
        filter: Option<proto::SubscribeFilter>,
    ) -> Result<proto::SubscriptionResult> {
        let params = proto::SubscribeParams { filter };
        let params_value = serde_json::to_value(params)?;
        self.call_typed(proto::METHOD_SUBSCRIBE, Some(params_value))
    }
}

impl Drop for Client {
    fn drop(&mut self) {
        match &self.writer {
            WriteHandle::Unix(stream_arc) => {
                if let Ok(guard) = stream_arc.lock() {
                    let _ = guard.shutdown(std::net::Shutdown::Both);
                }
            }
            WriteHandle::Tls { stop, .. } => {
                stop.store(true, Ordering::Relaxed);
            }
        }
        if let Some(handle) = self.io_handle.take() {
            let _ = handle.join();
        }
    }
}

#[cfg(test)]
mod tests {
    use super::{notify_closed, parse_remote_url, FrameReader, ResponseEnvelope};
    use std::collections::HashMap;
    use std::io::{self, ErrorKind, Read};
    use std::sync::{mpsc, Arc, Mutex};

    struct FragmentedReader {
        chunks: Vec<Result<Vec<u8>, ErrorKind>>,
        idx: usize,
    }

    impl Read for FragmentedReader {
        fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
            if self.idx >= self.chunks.len() {
                return Ok(0);
            }
            let item = &self.chunks[self.idx];
            self.idx += 1;
            match item {
                Ok(bytes) => {
                    let n = bytes.len().min(buf.len());
                    buf[..n].copy_from_slice(&bytes[..n]);
                    Ok(n)
                }
                Err(kind) => Err(io::Error::new(*kind, "simulated timeout")),
            }
        }
    }

    #[test]
    fn frame_reader_preserves_partial_header_and_body_across_would_block() {
        let payload = br#"{"jsonrpc":"2.0","id":1,"result":{"ok":true}}"#.to_vec();
        let len_bytes = (payload.len() as u32).to_be_bytes();
        let mut r = FragmentedReader {
            chunks: vec![
                Ok(len_bytes[..2].to_vec()),
                Err(ErrorKind::WouldBlock),
                Ok(len_bytes[2..].to_vec()),
                Err(ErrorKind::TimedOut),
                Ok(payload[..10].to_vec()),
                Err(ErrorKind::WouldBlock),
                Ok(payload[10..].to_vec()),
            ],
            idx: 0,
        };
        let mut fr = FrameReader::new();
        assert!(fr.try_read_frame(&mut r).unwrap().is_none());
        assert!(fr.try_read_frame(&mut r).unwrap().is_none());
        assert!(fr.try_read_frame(&mut r).unwrap().is_none());
        let got = fr.try_read_frame(&mut r).unwrap().expect("complete frame");
        assert_eq!(got, payload);
    }

    #[test]
    fn notify_closed_wakes_pending_callers_immediately() {
        let pending: Arc<Mutex<HashMap<String, mpsc::Sender<ResponseEnvelope>>>> =
            Arc::new(Mutex::new(HashMap::new()));
        let (tx, rx) = mpsc::channel();
        pending.lock().unwrap().insert("42".into(), tx);
        let (notif_tx, _notif_rx) = mpsc::channel();

        notify_closed(&pending, &notif_tx);
        assert!(pending.lock().unwrap().is_empty());
        assert!(rx.try_recv().is_err());
    }

    #[test]
    fn parse_valid_tls_url() {
        let (hp, sn) = parse_remote_url("tls://raspberrypi.tailca43fa.ts.net:8443").unwrap();
        assert_eq!(hp, "raspberrypi.tailca43fa.ts.net:8443");
        assert_eq!(sn, "raspberrypi.tailca43fa.ts.net");
    }

    #[test]
    fn parse_valid_ipv6_tls_url() {
        let (hp, sn) = parse_remote_url("tls://[::1]:8443").unwrap();
        assert_eq!(hp, "[::1]:8443");
        assert_eq!(sn, "::1");
    }

    #[test]
    fn reject_invalid_urls() {
        for bad in [
            "",
            "http://example.com:8443",
            "tls://",
            "tls://example.com",
            "tls://example.com:abc",
        ] {
            assert!(parse_remote_url(bad).is_err(), "expected error for {bad:?}");
        }
    }
}
