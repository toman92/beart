use crate::proto;
use anyhow::{bail, Context, Result};
use std::collections::HashMap;
use std::os::unix::net::UnixStream;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::mpsc::{self, Receiver, Sender};
use std::sync::{Arc, Mutex};
use std::thread::{self, JoinHandle};
use std::time::{Duration, Instant};

const REQUEST_TIMEOUT: Duration = Duration::from_secs(30);

pub struct Client {
    write_stream: Arc<Mutex<UnixStream>>,
    read_handle: Option<JoinHandle<()>>,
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

pub fn connect(socket_path: &str, token: &str) -> Result<Client> {
    let stream = UnixStream::connect(socket_path)
        .with_context(|| format!("connect to {}", socket_path))?;
    stream.set_read_timeout(Some(Duration::from_secs(300)))?;
    let reader = stream.try_clone().context("clone stream for reader")?;
    let write_stream = Arc::new(Mutex::new(stream));

    let pending: Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>> =
        Arc::new(Mutex::new(HashMap::new()));
    let (notif_tx, notif_rx) = mpsc::channel();

    let read_stream = reader;
    let pending_clone = pending.clone();
    let notif_tx_clone = notif_tx.clone();
    let read_handle = thread::spawn(move || {
        read_loop(read_stream, &pending_clone, &notif_tx_clone);
    });

    let (actor, protocol_version, server_info) = handshake(
        &write_stream,
        &pending,
        &notif_tx,
        token,
    )?;

    Ok(Client {
        write_stream,
        read_handle: Some(read_handle),
        pending,
        notif_tx,
        notif_rx,
        actor,
        protocol_version,
        server_info,
    })
}

fn handshake(
    write_stream: &Arc<Mutex<UnixStream>>,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    _notif_tx: &Sender<NotificationEnvelope>,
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
    {
        let mut stream = write_stream.lock().unwrap();
        proto::write_frame(&mut *stream, &req_raw).context("write hello frame")?;
    }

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

pub fn call_method(
    write_stream: &Arc<Mutex<UnixStream>>,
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
    {
        let mut stream = write_stream.lock().unwrap();
        proto::write_frame(&mut *stream, &req_raw).context("write request frame")?;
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

fn read_loop(
    mut stream: UnixStream,
    pending: &Arc<Mutex<HashMap<String, Sender<ResponseEnvelope>>>>,
    notif_tx: &Sender<NotificationEnvelope>,
) {
    loop {
        let raw = match proto::read_frame(&mut stream) {
            Ok(data) => data,
            Err(_e) => {
                let _ = notif_tx.send(NotificationEnvelope {
                    raw: Vec::new(),
                    notification: proto::Notification {
                        jsonrpc: "2.0".into(),
                        method: "connection.closed".into(),
                        params: None,
                    },
                });
                return;
            }
        };

        if raw.is_empty() {
            continue;
        }

        let id_present = {
            #[derive(serde::Deserialize)]
            struct IdCheck {
                #[serde(default)]
                id: Option<serde_json::Value>,
            }
            match serde_json::from_slice::<IdCheck>(&raw) {
                Ok(check) => check.id.is_some(),
                Err(_) => continue,
            }
        };

        if id_present {
            if let Ok(resp) = serde_json::from_slice::<proto::Response>(&raw) {
                let id_str = resp
                    .id
                    .as_ref()
                    .map(|v| v.to_string())
                    .unwrap_or_default();
                let mut p = pending.lock().unwrap();
                if let Some(tx) = p.remove(&id_str) {
                    let _ = tx.send(ResponseEnvelope { response: resp });
                }
            }
        } else {
            if let Ok(notif) = serde_json::from_slice::<proto::Notification>(&raw) {
                let env = NotificationEnvelope {
                    raw: raw.clone(),
                    notification: notif,
                };
                let _ = notif_tx.send(env);
            }
        }
    }
}

impl Client {
    pub fn call(&self, method: &str, params: Option<serde_json::Value>) -> Result<proto::Response> {
        call_method(&self.write_stream, &self.pending, method, params)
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
        if let Ok(guard) = self.write_stream.lock() {
            let _ = guard.shutdown(std::net::Shutdown::Both);
        }
        if let Some(handle) = self.read_handle.take() {
            let _ = handle.join();
        }
    }
}
